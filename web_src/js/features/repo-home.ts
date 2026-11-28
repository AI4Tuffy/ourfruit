import {stripTags} from '../utils.ts';
import {hideElem, queryElemChildren, showElem} from '../utils/dom.ts';
import {POST} from '../modules/fetch.ts';
import {showErrorToast, type Toast} from '../modules/toast.ts';
import {initDropdown, type DropdownItemData} from '../modules/dropdown.ts';
import {htmlEscape} from '../utils/html.ts';

const {appSubUrl} = window.config;

type TopicSearchResponse = {topics: Array<{topic_name: string}>};
type TopicResult = {name: string, value: string, text: string};

export function initRepoTopicBar() {
  const mgrBtn = document.querySelector<HTMLButtonElement>('#manage_topic');
  if (!mgrBtn) return;

  const editDiv = document.querySelector('#topic_edit')!;
  const viewDiv = document.querySelector('#repo-topics')!;
  const topicDropdown = editDiv.querySelector('.ui.dropdown')!;
  let lastErrorToast: Toast | null = null;

  mgrBtn.addEventListener('click', () => {
    hideElem([viewDiv, mgrBtn]);
    showElem(editDiv);
    topicDropdown.querySelector<HTMLInputElement>('input.search')!.focus();
  });

  document.querySelector('#cancel_topic_edit')!.addEventListener('click', () => {
    lastErrorToast?.hideToast();
    hideElem(editDiv);
    showElem([viewDiv, mgrBtn]);
    mgrBtn.focus();
  });

  document.querySelector<HTMLButtonElement>('#save_topic')!.addEventListener('click', async (e) => {
    lastErrorToast?.hideToast();
    const topics = editDiv.querySelector<HTMLInputElement>('input[name=topics]')!.value;

    const data = new FormData();
    data.append('topics', topics);

    const response = await POST((e.target as HTMLElement).getAttribute('data-link')!, {data});

    if (response.ok) {
      const responseData = await response.json();
      if (responseData.status === 'ok') {
        queryElemChildren(viewDiv, '.repo-topic', (el) => el.remove());
        if (topics.length) {
          const topicArray = topics.split(',');
          topicArray.sort();
          for (const topic of topicArray) {
            // TODO: sort items in topicDropdown, or items in edit div will have different order to the items in view div
            // !!!! it SHOULD and MUST match the code in "home_sidebar_top.tmpl" !!!!
            const link = document.createElement('a');
            link.classList.add('repo-topic', 'ui', 'large', 'label', 'gt-ellipsis');
            link.href = `${appSubUrl}/explore/repos?q=${encodeURIComponent(topic)}&topic=1`;
            link.textContent = topic;
            viewDiv.append(link);
          }
        }
        hideElem(editDiv);
        showElem([viewDiv, mgrBtn]);
      }
    } else if (response.status === 422) {
      // how to test: input topic like " invalid topic " (with spaces), and select it from the list, then "Save"
      const responseData = await response.json();
      lastErrorToast = showErrorToast(responseData.message, {duration: 5000});
      if (responseData.invalidTopics && responseData.invalidTopics.length > 0) {
        const {invalidTopics} = responseData;
        const topicLabels = queryElemChildren(topicDropdown, '.ui.label');
        for (const [index, value] of topics.split(',').entries()) {
          if (invalidTopics.includes(value)) {
            topicLabels[index].classList.remove('green');
            topicLabels[index].classList.add('red');
          }
        }
      }
    }
  });

  initDropdown(topicDropdown, {
    allowAdditions: true,
    forceSelection: false,
    fullTextSearch: 'exact',
    fetch: {
      url: `${appSubUrl}/explore/topics/search?q={query}`,
      throttle: 500,
      onResponse(res: TopicSearchResponse, rawQuery: string): DropdownItemData[] {
        const query = stripTags(rawQuery.trim());
        let foundQuery = false;
        const currentTopics = Array.from(queryElemChildren(topicDropdown, '.ui.label.visible'), (el) => el.getAttribute('data-value'));
        const results: TopicResult[] = [];

        for (const {topic_name} of res.topics || []) {
          if (currentTopics.includes(topic_name)) continue;
          if (topic_name.toLowerCase() === query.toLowerCase()) foundQuery = true;
          results.push({name: htmlEscape(topic_name), value: topic_name, text: topic_name});
        }

        if (query.length > 0 && !foundQuery) {
          results.unshift({name: htmlEscape(query), value: query, text: query});
        } else if (query.length > 0 && foundQuery) {
          results.sort((a, b) => {
            if (a.text.toLowerCase() === query.toLowerCase()) return -1;
            if (b.text.toLowerCase() === query.toLowerCase()) return 1;
            if (a.text > b.text) return -1;
            if (a.text < b.text) return 1;
            return 0;
          });
        }

        return results;
      },
    },
    onLabelCreate(elLabel: HTMLElement, value: string) {
      const normalized = value.toLowerCase().trim();
      elLabel.setAttribute('data-value', normalized);
      elLabel.firstChild!.textContent = normalized;
    },
    onAdd(addedValue: string, _addedText: string, elChoice: HTMLElement) {
      const normalized = addedValue.toLowerCase().trim();
      elChoice.setAttribute('data-value', normalized);
      elChoice.setAttribute('data-text', normalized);
    },
  });
}
