import {copyFile,mkdir} from 'node:fs/promises';
import {fileURLToPath} from 'node:url';
import path from 'node:path';
import {templates,createComposition} from './composition.mjs';
const root=fileURLToPath(new URL('../frontend/public/motion/',import.meta.url));
await mkdir(root,{recursive:true});
await copyFile(new URL('../build/appicon.png',import.meta.url),path.join(root,'icon.png'));
for (const template of templates) {
  for(const orientation of ['landscape','portrait']) {
    await createComposition(template.id,path.join(root,template.id,orientation),{orientation});
  }
}
