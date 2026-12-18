// Copyright 2016 The Gogs Authors. All rights reserved.
// SPDX-License-Identifier: MIT

package repo

import (
	"bytes"
	"fmt"
	"io"
	"net/http"
	"path"
	"strings"

	git_model "github.com/AI4Tuffy/ourfruit/models/git"
	"github.com/AI4Tuffy/ourfruit/models/issues"
	"github.com/AI4Tuffy/ourfruit/modules/charset"
	"github.com/AI4Tuffy/ourfruit/modules/httplib"
	"github.com/AI4Tuffy/ourfruit/modules/setting"
	"github.com/AI4Tuffy/ourfruit/modules/templates"
	"github.com/AI4Tuffy/ourfruit/modules/util"
	"github.com/AI4Tuffy/ourfruit/modules/web"
	"github.com/AI4Tuffy/ourfruit/services/context"
	"github.com/AI4Tuffy/ourfruit/services/context/upload"
	"github.com/AI4Tuffy/ourfruit/services/forms"
	"github.com/AI4Tuffy/ourfruit/services/paper"
	files_service "github.com/AI4Tuffy/ourfruit/services/repository/files"
)

const (
	tplEditFile        templates.TplName = "repo/editor/edit"
	tplEditDiffPreview templates.TplName = "repo/editor/diff_preview"
	tplDeleteFile      templates.TplName = "repo/editor/delete"
	tplUploadFile      templates.TplName = "repo/editor/upload"

	editorCommitChoiceDirect    string = "direct"
	editorCommitChoiceNewBranch string = "commit-to-new-branch"
)

func prepareEditorPage(ctx *context.Context, editorAction string) *context.CommitFormOptions {
	prepareHomeTreeSideBarSwitch(ctx)
	return prepareEditorPageFormOptions(ctx, editorAction)
}

func canProposeEditorChanges(ctx *context.Context) bool {
	return ctx.Repo.PullRequestCtx != nil && ctx.Repo.PullRequestCtx.CanCreateNewPull()
}

func prepareEditorPageFormOptions(ctx *context.Context, editorAction string) *context.CommitFormOptions {
	cleanedTreePath := files_service.CleanGitTreePath(ctx.Repo.TreePath)
	if cleanedTreePath != ctx.Repo.TreePath {
		redirectTo := fmt.Sprintf("%s/%s/%s/%s", ctx.Repo.RepoLink, editorAction, util.PathEscapeSegments(ctx.Repo.BranchName), util.PathEscapeSegments(cleanedTreePath))
		if ctx.Req.URL.RawQuery != "" {
			redirectTo += "?" + ctx.Req.URL.RawQuery
		}
		ctx.Redirect(redirectTo)
		return nil
	}

	commitFormOptions, err := context.PrepareCommitFormOptions(ctx, ctx.Doer, ctx.Repo.Repository, ctx.Repo.Permission, ctx.Repo.RefFullName)
	if err != nil {
		ctx.ServerErrorAuto(err)
		return nil
	}

	if commitFormOptions.NeedFork {
		ctx.NotFound()
		return nil
	}

	commitFormOptions.CanCreatePullRequest = canProposeEditorChanges(ctx)
	ctx.Data["BranchLink"] = ctx.Repo.RepoLink + "/src/" + ctx.Repo.RefTypeNameSubURL()
	ctx.Data["TreePath"] = ctx.Repo.TreePath
	ctx.Data["CommitFormOptions"] = commitFormOptions

	// for online editor
	editOnly := ctx.FormString("return_uri") != ""
	ctx.Data["IsEditingFileOnly"] = editOnly
	ctx.Data["ReturnURI"] = ctx.FormString("return_uri")
	if ctx.Repo.BranchName == ctx.Repo.Repository.DefaultBranch && editorAction != "_delete" {
		prepareDraftEditor(ctx, editorAction)
	}

	// form fields
	ctx.Data["commit_summary"] = ""
	ctx.Data["commit_message"] = ""
	propose := ctx.FormBool("propose") && !editOnly && ctx.Data["DraftSaveText"] != nil && commitFormOptions.CanCreatePullRequest
	ctx.Data["ProposeToDraft"] = propose
	ctx.Data["commit_choice"] = util.Iif(commitFormOptions.CanCommitToBranch && !propose, editorCommitChoiceDirect, editorCommitChoiceNewBranch)
	ctx.Data["last_commit"] = ctx.Repo.CommitID
	return commitFormOptions
}

// prepareDraftEditor makes the commit form speak about the working draft when the manuscript or its materials are edited.
func prepareDraftEditor(ctx *context.Context, editorAction string) {
	switch {
	case path.Join(ctx.Repo.TreePath, ctx.FormString("filename")) == paper.ManuscriptPath && editorAction != "_upload":
		ctx.Data["DraftSaveText"] = ctx.Tr("repo.paper.save_manuscript")
		ctx.Data["ReturnURI"] = util.IfZero(ctx.FormString("return_uri"), ctx.Repo.RepoLink+"?draft=true")
	case isMaterialsPath(ctx.Repo.TreePath):
		ctx.Data["DraftSaveText"] = ctx.Tr(util.Iif(editorAction == "_upload", "repo.paper.submit_materials", "repo.paper.save_document"))
		if editorAction != "_edit" {
			ctx.Data["IsAddingMaterials"] = true
			ctx.Data["RepositoryUploadEnabled"] = setting.Repository.Upload.Enabled
			ctx.Data["ReturnURI"] = util.IfZero(ctx.FormString("return_uri"), ctx.Repo.RepoLink+"/materials?draft=true") // the directory might not exist yet
		}
	}
}

func isMaterialsPath(treePath string) bool {
	return treePath == paper.MaterialsDir || strings.HasPrefix(treePath, paper.MaterialsDir+"/")
}

func prepareTreePathFieldsAndPaths(ctx *context.Context, treePath string) {
	// show the tree path fields in the "breadcrumb" and help users to edit the target tree path
	ctx.Data["TreeNames"], ctx.Data["TreePaths"] = getParentTreeFields(strings.TrimPrefix(treePath, "/"))
}

type preparedEditorCommitForm[T any] struct {
	form              T
	commonForm        *forms.CommitCommonForm
	CommitFormOptions *context.CommitFormOptions
	OldBranchName     string
	NewBranchName     string
	GitCommitter      *files_service.IdentityOptions
}

func (f *preparedEditorCommitForm[T]) GetCommitMessage(defaultCommitMessage string) string {
	commitMessage := util.IfZero(strings.TrimSpace(f.commonForm.CommitSummary), defaultCommitMessage)
	if body := strings.TrimSpace(f.commonForm.CommitMessage); body != "" {
		commitMessage += "\n\n" + body
	}
	return commitMessage
}

func prepareEditorCommitSubmittedForm[T forms.CommitCommonFormInterface](ctx *context.Context) *preparedEditorCommitForm[T] {
	form := web.GetForm[T](ctx)
	if ctx.HasError() {
		if ctx.Data["Err_NewBranchName"] == true {
			ctx.JSONError(ctx.Tr("repo.paper.copy_failed"))
		} else if ctx.Data["Err_CommitChoice"] == true {
			ctx.JSONError(ctx.Tr("repo.editor.save_failed"))
		} else {
			ctx.JSONError(ctx.GetErrMsg())
		}
		return nil
	}

	commonForm := form.GetCommitCommonForm()
	commonForm.TreePath = files_service.CleanGitTreePath(commonForm.TreePath)

	commitFormOptions, err := context.PrepareCommitFormOptions(ctx, ctx.Doer, ctx.Repo.Repository, ctx.Repo.Permission, ctx.Repo.RefFullName)
	if err != nil {
		editorHandleFileOperationError(ctx, err)
		return nil
	}
	if commitFormOptions.NeedFork {
		// It shouldn't happen, because we should have done the checks in the "GET" request. But just in case.
		ctx.JSONError(ctx.Locale.TrString("error.not_found"))
		return nil
	}

	// check commit behavior
	if ctx.FormString("from_base_branch") != "" {
		ctx.NotFound()
		return nil
	}
	commitToNewBranch := commonForm.CommitChoice == editorCommitChoiceNewBranch
	targetBranchName := util.Iif(commitToNewBranch, commonForm.NewBranchName, ctx.Repo.BranchName)
	if commitToNewBranch && targetBranchName == "" {
		targetBranchName = getUniquePatchBranchName(ctx, ctx.Doer.LowerName, commitFormOptions.TargetRepo)
		if targetBranchName == "" {
			ctx.JSONError(ctx.Tr("repo.paper.copy_failed"))
			return nil
		}
	}
	if targetBranchName == ctx.Repo.BranchName && !commitFormOptions.CanCommitToBranch {
		ctx.JSONError(ctx.Tr("repo.editor.save_denied"))
		return nil
	}

	if !issues.CanMaintainerWriteToBranch(ctx, ctx.Repo.Permission, targetBranchName, ctx.Doer) {
		ctx.NotFound()
		return nil
	}

	// Committer user info
	gitCommitter, valid := WebGitOperationGetCommitChosenEmailIdentity(ctx, commonForm.CommitEmail)
	if !valid {
		ctx.JSONError(ctx.Tr("repo.editor.invalid_commit_email"))
		return nil
	}

	if commitToNewBranch {
		// if target branch exists, we should stop
		targetBranchExists, err := git_model.IsBranchExist(ctx, commitFormOptions.TargetRepo.ID, targetBranchName)
		if err != nil {
			editorHandleFileOperationError(ctx, err)
			return nil
		} else if targetBranchExists {
			ctx.JSONError(ctx.Tr("repo.paper.copy_failed"))
			return nil
		}
	}

	return &preparedEditorCommitForm[T]{
		form:              form,
		commonForm:        commonForm,
		CommitFormOptions: commitFormOptions,
		OldBranchName:     ctx.Repo.BranchName,
		NewBranchName:     targetBranchName,
		GitCommitter:      gitCommitter,
	}
}

// redirectForCommitChoice redirects after committing the edit to a branch
func redirectForCommitChoice[T any](ctx *context.Context, parsed *preparedEditorCommitForm[T], treePath string) {
	// when editing a file in a PR, it should return to the origin location
	if returnURI := ctx.FormString("return_uri"); returnURI != "" && httplib.IsCurrentGiteaSiteURL(ctx, returnURI) {
		ctx.JSONRedirect(returnURI)
		return
	}

	if parsed.commonForm.CommitChoice == editorCommitChoiceNewBranch && canProposeEditorChanges(ctx) {
		compareURL := ctx.Repo.RepoLink + "/compare/" + util.PathEscapeSegments(parsed.OldBranchName) + "..." + util.PathEscapeSegments(parsed.NewBranchName)
		if parsed.OldBranchName == ctx.Repo.Repository.DefaultBranch && (treePath == paper.ManuscriptPath || isMaterialsPath(treePath)) {
			compareURL += "?expand=1"
		}
		ctx.JSONRedirect(compareURL)
		return
	}

	if parsed.NewBranchName == ctx.Repo.Repository.DefaultBranch {
		switch {
		case treePath == paper.ManuscriptPath:
			ctx.JSONRedirect(ctx.Repo.RepoLink + "?draft=true")
			return
		case isMaterialsPath(treePath):
			ctx.JSONRedirect(ctx.Repo.RepoLink + "/materials?draft=true")
			return
		}
	}

	// redirect to the newly updated file
	redirectTo := ctx.Repo.RepoLink + "/src/branch/" + util.PathEscapeSegments(parsed.NewBranchName) + "/" + util.PathEscapeSegments(treePath)
	redirectTo = strings.TrimSuffix(redirectTo, "/")
	ctx.JSONRedirect(redirectTo)
}

func editFileOpenExisting(ctx *context.Context) (prefetch []byte, dataRc io.ReadCloser, fInfo *fileInfo) {
	entry, err := ctx.Repo.Commit.GetTreeEntryByPath(ctx, ctx.Repo.GitRepo, ctx.Repo.TreePath)
	if err != nil {
		HandleGitError(ctx, err)
		return nil, nil, nil
	}

	// No way to edit a directory online.
	if entry.IsDir() {
		ctx.NotFound()
		return nil, nil, nil
	}

	blob := entry.Blob(ctx.Repo.GitRepo)
	buf, dataRc, fInfo, err := getFileReader(ctx, ctx.Repo.Repository.ID, blob)
	if err != nil {
		ctx.ServerErrorAuto(err)
		return nil, nil, nil
	}

	return buf, dataRc, fInfo
}

func EditFile(ctx *context.Context) {
	editorAction := ctx.PathParam("editor_action")
	isNewFile := editorAction == "_new"
	ctx.Data["IsNewFile"] = isNewFile

	// Check if the filename (and additional path) is specified in the querystring
	// (filename is a misnomer, but kept for compatibility with GitHub)
	urlQuery := ctx.Req.URL.Query()
	queryFilename := urlQuery.Get("filename")
	if queryFilename != "" && !isNewFile {
		newTreePath := path.Join(ctx.Repo.TreePath, queryFilename)
		redirectTo := fmt.Sprintf("%s/%s/%s/%s", ctx.Repo.RepoLink, editorAction, util.PathEscapeSegments(ctx.Repo.BranchName), util.PathEscapeSegments(newTreePath))
		urlQuery.Del("filename")
		if newQueryParams := urlQuery.Encode(); newQueryParams != "" {
			redirectTo += "?" + newQueryParams
		}
		ctx.Redirect(redirectTo)
		return
	}

	// on the "New File" page, we should add an empty path field to make end users could input a new name
	editTreePath := util.Iif(isNewFile, ctx.Repo.TreePath+"/", ctx.Repo.TreePath)
	if queryFilename != "" {
		editTreePath = files_service.CleanGitTreePath(path.Join(ctx.Repo.TreePath, queryFilename))
	}
	prepareTreePathFieldsAndPaths(ctx, editTreePath)

	prepareEditorPage(ctx, editorAction)
	if ctx.Written() {
		return
	}

	if queryFilename != "" {
		ctx.Data["TreePath"] = editTreePath
	}
	if !isNewFile {
		prefetch, dataRc, fInfo := editFileOpenExisting(ctx)
		if ctx.Written() {
			return
		}
		defer dataRc.Close()

		ctx.Data["FileSize"] = fInfo.blobSize

		// Only some file types are editable online as text.
		if !fInfo.st.IsRepresentableAsText() {
			ctx.Data["NotEditableReason"] = ctx.Tr("repo.editor.cannot_edit_non_text_files")
		} else if fInfo.blobSize >= setting.UI.MaxDisplayFileSize {
			ctx.Data["NotEditableReason"] = ctx.Tr("repo.editor.cannot_edit_too_large_file")
		}

		if ctx.Data["NotEditableReason"] == nil {
			buf, err := io.ReadAll(io.MultiReader(bytes.NewReader(prefetch), dataRc))
			if err != nil {
				ctx.ServerErrorAuto(err)
				return
			}
			ctx.Data["FileContent"] = string(charset.ToUTF8(buf, charset.ConvertOpts{KeepBOM: true, ErrorReturnOrigin: true}))
		}
	}

	if editTreePath == paper.ManuscriptPath && ctx.Data["NotEditableReason"] == nil {
		raw, _ := ctx.Data["FileContent"].(string)
		prepareManuscriptForm(ctx, raw)
	}
	editorConfig := getCodeEditorConfigByEditorconfig(ctx, editTreePath)
	editorConfig.Autofocus = !isNewFile && ctx.Data["ManuscriptFields"] == nil
	if ctx.Data["ManuscriptFields"] != nil {
		editorConfig.LineWrap = true
	}
	if isNewFile && queryFilename == "" {
		editorConfig.Filename = ""
	}
	ctx.Data["CodeEditorConfig"] = editorConfig
	ctx.HTML(http.StatusOK, tplEditFile)
}

func EditFilePost(ctx *context.Context) {
	editorAction := ctx.PathParam("editor_action")
	isNewFile := editorAction == "_new"
	parsed := prepareEditorCommitSubmittedForm[*forms.EditRepoFileForm](ctx)
	if ctx.Written() {
		return
	}

	defaultCommitMessage := util.Iif(isNewFile, ctx.Locale.TrString("repo.editor.add", parsed.form.TreePath), ctx.Locale.TrString("repo.editor.update", parsed.form.TreePath))

	var operation string
	if isNewFile {
		operation = "create"
	} else if parsed.form.Content.Has() {
		// The form content only has data if the file is representable as text and not too large.
		operation = "update"
	} else if ctx.Repo.TreePath != parsed.form.TreePath {
		// If it doesn't have data, the only possible operation is a "rename"
		operation = "rename"
	} else {
		// It should never happen, just in case
		ctx.JSONError(ctx.Tr("error.occurred"))
		return
	}

	content := parsed.form.Content.Value()
	var files []*files_service.ChangeRepoFile
	if ctx.Req.PostForm.Has("paper_fields") {
		if parsed.form.TreePath != paper.ManuscriptPath || (!isNewFile && (ctx.Repo.TreePath != paper.ManuscriptPath || !parsed.form.Content.Has())) {
			ctx.JSONError(ctx.Tr("repo.paper.invalid_details"))
			return
		}
		var raw string
		if !isNewFile {
			entry, err := paper.ManuscriptEntry(ctx, ctx.Repo.GitRepo, ctx.Repo.Commit)
			if err != nil {
				ctx.JSONErrorAuto(err)
				return
			}
			blob := entry.Blob(ctx.Repo.GitRepo)
			if blob.Size(ctx) >= setting.UI.MaxDisplayFileSize {
				ctx.JSONError(ctx.Tr("repo.editor.cannot_edit_too_large_file"))
				return
			}
			raw, err = blob.GetBlobContent(ctx, setting.UI.MaxDisplayFileSize)
			if err != nil {
				ctx.JSONErrorAuto(err)
				return
			}
		}
		var draft *paper.Manuscript
		var err error
		if !isNewFile {
			draft, err = splitDraft(ctx)
		}
		if err != nil {
			ctx.JSONErrorAuto(err)
			return
		}
		if draft != nil && draft.Metadata.MultiFile {
			meta, body, err := editSplitDraft(ctx, draft, content)
			if err != nil {
				ctx.JSONErrorAuto(err)
				return
			}
			parts, err := paper.SplitFiles(meta, body)
			if err != nil {
				ctx.JSONErrorAuto(err)
				return
			}
			for name, data := range parts {
				if int64(len(data)) >= setting.UI.MaxDisplayFileSize {
					ctx.JSONError(ctx.Tr("repo.editor.cannot_edit_too_large_file"))
					return
				}
				files = append(files, &files_service.ChangeRepoFile{Operation: "update", TreePath: name, ContentReader: strings.NewReader(data)})
			}
		} else {
			updated, err := submittedManuscript(ctx, raw, content)
			if err != nil {
				ctx.JSONErrorAuto(err)
				return
			}
			content = updated
		}
		defaultCommitMessage = ctx.Locale.TrString("repo.paper.save_manuscript")
	} else {
		content = strings.ReplaceAll(content, "\r", "")
	}

	if len(files) == 0 {
		files = []*files_service.ChangeRepoFile{{Operation: operation, FromTreePath: ctx.Repo.TreePath, TreePath: parsed.form.TreePath, ContentReader: strings.NewReader(content)}}
	}
	_, err := files_service.ChangeRepoFiles(ctx, ctx.Repo.Repository, ctx.Doer, &files_service.ChangeRepoFilesOptions{
		LastCommitID: parsed.form.LastCommit,
		OldBranch:    parsed.OldBranchName,
		NewBranch:    parsed.NewBranchName,
		Message:      parsed.GetCommitMessage(defaultCommitMessage),
		Files:        files,
		Signoff:      parsed.form.Signoff,
		Author:       parsed.GitCommitter,
		Committer:    parsed.GitCommitter,
	})
	if err != nil {
		editorHandleFileOperationError(ctx, err)
		return
	}

	redirectForCommitChoice(ctx, parsed, parsed.form.TreePath)
}

// DeleteFile render delete file page
func DeleteFile(ctx *context.Context) {
	prepareEditorPage(ctx, "_delete")
	if ctx.Written() {
		return
	}
	ctx.Data["PageIsDelete"] = true
	prepareTreePathFieldsAndPaths(ctx, ctx.Repo.TreePath)
	ctx.HTML(http.StatusOK, tplDeleteFile)
}

// DeleteFilePost response for deleting file or directory
func DeleteFilePost(ctx *context.Context) {
	parsed := prepareEditorCommitSubmittedForm[*forms.DeleteRepoFileForm](ctx)
	if ctx.Written() {
		return
	}

	treePath := ctx.Repo.TreePath
	if treePath == "" {
		ctx.JSONError("cannot delete root directory") // it should not happen unless someone is trying to be malicious
		return
	}

	// Check if the path is a directory
	entry, err := ctx.Repo.Commit.GetTreeEntryByPath(ctx, ctx.Repo.GitRepo, treePath)
	if err != nil {
		editorHandleFileOperationError(ctx, err)
		return
	}

	var commitMessage string
	if entry.IsDir() {
		commitMessage = parsed.GetCommitMessage(ctx.Locale.TrString("repo.editor.delete_directory", treePath))
	} else {
		commitMessage = parsed.GetCommitMessage(ctx.Locale.TrString("repo.editor.delete", treePath))
	}

	_, err = files_service.ChangeRepoFiles(ctx, ctx.Repo.Repository, ctx.Doer, &files_service.ChangeRepoFilesOptions{
		LastCommitID: parsed.form.LastCommit,
		OldBranch:    parsed.OldBranchName,
		NewBranch:    parsed.NewBranchName,
		Files: []*files_service.ChangeRepoFile{
			{
				Operation:         "delete",
				TreePath:          treePath,
				DeleteRecursively: true,
			},
		},
		Message:   commitMessage,
		Signoff:   parsed.form.Signoff,
		Author:    parsed.GitCommitter,
		Committer: parsed.GitCommitter,
	})
	if err != nil {
		editorHandleFileOperationError(ctx, err)
		return
	}

	if entry.IsDir() {
		ctx.Flash.Success(ctx.Tr("repo.editor.directory_delete_success", treePath))
	} else {
		ctx.Flash.Success(ctx.Tr("repo.editor.file_delete_success", treePath))
	}
	redirectTreePath := getClosestParentWithFiles(ctx, ctx.Repo.GitRepo, parsed.NewBranchName, treePath)
	redirectForCommitChoice(ctx, parsed, redirectTreePath)
}

func UploadFile(ctx *context.Context) {
	ctx.Data["PageIsUpload"] = true
	prepareTreePathFieldsAndPaths(ctx, ctx.Repo.TreePath)
	opts := prepareEditorPage(ctx, "_upload")
	if ctx.Written() {
		return
	}
	upload.AddUploadContextForRepo(ctx, opts.TargetRepo)

	ctx.HTML(http.StatusOK, tplUploadFile)
}

func UploadFilePost(ctx *context.Context) {
	parsed := prepareEditorCommitSubmittedForm[*forms.UploadRepoFileForm](ctx)
	if ctx.Written() {
		return
	}

	defaultCommitMessage := ctx.Locale.TrString("repo.editor.upload_files_to_dir", util.IfZero(parsed.form.TreePath, "/"))
	err := files_service.UploadRepoFiles(ctx, ctx.Repo.Repository, ctx.Doer, &files_service.UploadRepoFileOptions{
		LastCommitID: parsed.form.LastCommit,
		OldBranch:    parsed.OldBranchName,
		NewBranch:    parsed.NewBranchName,
		TreePath:     parsed.form.TreePath,
		Message:      parsed.GetCommitMessage(defaultCommitMessage),
		Files:        parsed.form.Files,
		Signoff:      parsed.form.Signoff,
		Author:       parsed.GitCommitter,
		Committer:    parsed.GitCommitter,
	})
	if err != nil {
		editorHandleFileOperationError(ctx, err)
		return
	}
	redirectForCommitChoice(ctx, parsed, parsed.form.TreePath)
}
