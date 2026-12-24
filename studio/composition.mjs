import {readFile,writeFile,mkdir,copyFile} from 'node:fs/promises';
import path from 'node:path';
import {prepareFonts} from './fonts.mjs';
import {fileURLToPath} from 'node:url';
import {createRequire} from 'node:module';
const studio = path.dirname(fileURLToPath(import.meta.url));
const requireFrontend = createRequire(new URL('../frontend/package.json', import.meta.url));
export const templates = JSON.parse(await readFile(path.join(studio,'templates.json'),'utf8'));
export async function createComposition(id, directory, options = {}, sharedFonts=false) {
  const template = templates.find(item => item.id === id);
  if (!template) throw new Error('未知模板 ID');
  const {orientation='landscape', resolution='1080p', params={}, duration=template.duration} = options;
  if (!['landscape','portrait'].includes(orientation) || !['1080p','4k'].includes(resolution)) throw new Error('无效输出规格');
  if (!Number.isFinite(duration) || duration <= 0 || duration > 600) throw new Error('时长需在 0 到 600 秒之间');
  const settings = {...template, duration};
  for (const [key,value] of Object.entries(params)) {
    if (!['color','text','subtitle','value','image'].includes(key)) throw new Error('未知参数 '+key);
    if (key === 'value' ? !Number.isFinite(value) : typeof value !== 'string') throw new Error('参数类型错误 '+key);
    settings[key]=value;
  }
  if (!/^#[0-9a-f]{6}$/i.test(settings.color)) throw new Error('颜色需要六位 HEX');
  let width=1920,height=1080;
  if (orientation==='portrait') [width,height]=[height,width];
  if (resolution==='4k') {width*=2;height*=2}
  await mkdir(directory,{recursive:true});
  if (settings.image) {
    const ext=path.extname(settings.image).toLowerCase();
    if (!['.png','.jpg','.jpeg','.webp'].includes(ext)) throw new Error('仅支持 PNG、JPEG、WebP 图片');
    await copyFile(settings.image,path.join(directory,'avatar'+ext));
    settings.image='avatar'+ext;
  }
  if (!sharedFonts) await prepareFonts(path.join(directory,'fonts'));
  const frame=await readFile(path.join(studio,'frame.html'),'utf8');
  const html=frame.replace('./fonts/font.css',sharedFonts?'../../fonts/font.css':'./fonts/font.css').replace('__D__',String(duration)).replace('__W__',String(width)).replace('__H__',String(height)).replace('__PARAMS__',()=>JSON.stringify(settings).replaceAll('<','\\u003c'));
  await Promise.all([writeFile(path.join(directory,'index.html'),html),copyFile(requireFrontend.resolve('gsap/dist/gsap.min.js'),path.join(directory,'gsap.min.js')),copyFile(path.join(studio,'motion.js'),path.join(directory,'motion.js'))]);
}
if (process.argv[1] && path.resolve(process.argv[1])===fileURLToPath(import.meta.url)) {
  const [id,dir,config] = process.argv.slice(2);
  if (!id || !dir) throw new Error('用法: node studio/composition.mjs <motionId> <输出工作目录> [参数文件.json]');
  await createComposition(id,dir,config?JSON.parse(await readFile(config,'utf8')):{});
}
