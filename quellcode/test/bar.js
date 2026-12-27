require('./de.js');
// Opens a view through the bar: first its group, then the view. It takes what pilots call the view, too.
const { VIEWS, GROUPS } = require('../web/views.js');
module.exports = async (page, label) => {
  const id = Object.keys(VIEWS).find((k) => k !== 'cam' && [VIEWS[k].label, VIEWS[k].code].includes(label));
  const find = async () => { for (const k of label === 'Blick' ? ['win', 'cam'] : [id]) if (await page.locator(`#views [data-view=${k}]`).count()) return page.locator(`#views [data-view=${k}]`); };
  let button = await find();
  if (!button) {
    await page.click(`#groups button:text-is("${GROUPS.find((g) => g.ids.includes(id)).label}")`);
    button = await find();
  }
  await button.click();
};
