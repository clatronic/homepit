// Draws the program's icon and the installer's pictures from winres/icon.svg, side.html and header.html. Needs Playwright and ImageMagick.
const path = require('path');
const { execFileSync } = require('child_process');
const { chromium } = require('playwright');
const root = path.join(__dirname, '..');
(async () => {
  const browser = await chromium.launch();
  const shot = async (file, width, height, out) => {
    const page = await browser.newPage({ viewport: { width, height } });
    await page.goto(`file://${path.join(root, file)}`);
    await page.screenshot({ path: out });
    await page.close();
  };
  await shot('winres/icon.svg', 512, 512, path.join(root, 'web/icon.png'));
  for (const [name, w, h] of [['side', 328, 628], ['header', 300, 114]]) {
    await shot(`installer/${name}.html`, w, h, `/tmp/${name}.png`);
    execFileSync('convert', [`/tmp/${name}.png`, '-alpha', 'off', '-type', 'truecolor', `BMP3:${path.join(__dirname, `${name}.bmp`)}`]);
  }
  await browser.close();
  // Windows shows the icon without a mask, so it gets round corners here. Small sizes drop the empty border.
  execFileSync('convert', [path.join(root, 'web/icon.png'), '-crop', '388x388+62+62', '+repage', '(', '-size', '388x388', 'xc:black', '-fill', 'white', '-draw', 'roundrectangle 0,0,387,387,84,84', ')', '-alpha', 'off', '-compose', 'CopyOpacity', '-composite', '-define', 'icon:auto-resize=256,64,48,32,24,20,16', path.join(root, 'winres/flypad.ico')]);
})();
