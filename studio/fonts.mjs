import {access,copyFile,mkdir,writeFile} from 'node:fs/promises';
import path from 'node:path';
import {fileURLToPath} from 'node:url';

const localFonts=fileURLToPath(new URL('./local-fonts/',import.meta.url));
const faces=[['55-Regular',400],['75-SemiBold',600]];

export async function prepareFonts(destination) {
  await mkdir(destination,{recursive:true});
  const rules=[];
  for (const [face,weight] of faces) {
    const file='AlibabaPuHuiTi-3-'+face+'.woff2';
    const source=path.join(localFonts,file);
    try {await access(source)} catch(error) {if(error.code==='ENOENT')continue;throw error}
    await copyFile(source,path.join(destination,file));
    rules.push('@font-face{font-family:MotionPuHui;src:url("./'+file+'") format("woff2");font-weight:'+weight+';font-display:swap}');
  }
  await writeFile(path.join(destination,'font.css'),rules.join('\n'));
}
