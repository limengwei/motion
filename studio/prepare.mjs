import {copyFile,mkdir} from 'node:fs/promises';
import {fileURLToPath} from 'node:url';
import path from 'node:path';
import {prepareFonts} from './fonts.mjs';
import {templates,createComposition} from './composition.mjs';
const root=fileURLToPath(new URL('../frontend/public/motion/',import.meta.url));
await mkdir(root,{recursive:true});
await copyFile(new URL('../build/appicon.png',import.meta.url),path.join(root,'icon.png'));
await prepareFonts(path.join(root,'fonts'));
for (const template of templates) {
  for(const orientation of ['landscape','portrait']) {
    await createComposition(template.id,path.join(root,template.id,orientation),{orientation},true);
  }
}
