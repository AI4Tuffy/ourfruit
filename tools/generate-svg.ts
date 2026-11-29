#!/usr/bin/env node
import {optimize} from 'svgo';
import {dirname, parse} from 'node:path';
import {globSync, readFileSync} from 'node:fs';
import {readFile, writeFile, mkdir} from 'node:fs/promises';
import {fileURLToPath} from 'node:url';
import {exit} from 'node:process';

const glob = (pattern: string) => globSync(pattern, {cwd: dirname(import.meta.dirname)});

type Opts = {
  prefix?: string,
  fullName?: string,
};

async function processAssetsSvgFile(path: string, {prefix, fullName}: Opts = {}) {
  let name = fullName;
  if (!name) {
    name = parse(path).name;
    if (prefix) name = `${prefix}-${name}`;
    if (prefix === 'octicon') name = name.replace(/-[0-9]+$/, ''); // chop of '-16' on octicons
  }
  // Set the `xmlns` attribute so that the files are displayable in standalone documents
  // The svg backend module will strip the attribute during startup for inline display
  const {data} = optimize(await readFile(path, 'utf8'), {
    plugins: [
      {name: 'preset-default'},
      {name: 'removeDimensions'},
      {name: 'removeTitle'},
      {name: 'prefixIds', params: {prefix: () => name}},
      {name: 'addClassesToSVGElement', params: {classNames: ['svg', name]}},
      {
        name: 'addAttributesToSVGElement', params: {
          attributes: [
            {'xmlns': 'http://www.w3.org/2000/svg'},
            {'width': '16'}, {'height': '16'}, {'aria-hidden': 'true'},
          ],
        },
      },
    ],
  });
  await writeFile(fileURLToPath(new URL(`../public/assets/img/svg/${name}.svg`, import.meta.url)), data);
}

function processAssetsSvgFiles(pattern: string, opts: Opts = {}) {
  return glob(pattern).map((path) => processAssetsSvgFile(path, opts));
}

// Octicons are only kept when referenced. Besides literal "octicon-<name>", names are also built at runtime
// from bare strings (e.g. `printf "octicon-%s" .Type.Icon`), so any quoted string equal to an icon name keeps it.
function collectUsedOcticons(available: Set<string>) {
  const used = new Set<string>();
  const sources = glob('{templates,web_src/js,modules,routers,services,models,cmd,options/markup}/**/*.{tmpl,ts,vue,go}');
  for (const file of sources) {
    const content = readFileSync(file, 'utf8');
    for (const [, name] of content.matchAll(/octicon-([a-z0-9-]+)/g)) used.add(name);
    for (const [, name] of content.matchAll(/["'`]([a-z][a-z0-9-]*)["'`]/g)) {
      if (available.has(name)) used.add(name);
    }
  }
  return used;
}

function processOcticons() {
  const files = glob('node_modules/@primer/octicons/build/svg/*-16.svg');
  const nameOf = (path: string) => parse(path).name.replace(/-16$/, '');
  const used = collectUsedOcticons(new Set(files.map(nameOf)));
  return files.filter((path) => used.has(nameOf(path))).map((path) => processAssetsSvgFile(path, {prefix: 'octicon'}));
}

async function main() {
  await mkdir(fileURLToPath(new URL('../public/assets/img/svg', import.meta.url)), {recursive: true});
  await Promise.all([
    ...processOcticons(),
    ...processAssetsSvgFiles('web_src/svg/*.svg'),
    ...processAssetsSvgFiles('public/assets/img/gitea.svg', {fullName: 'gitea-gitea'}),
  ]);
}

try {
  await main();
} catch (err) {
  console.error(err);
  exit(1);
}
