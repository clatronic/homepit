// The files of the pages use what sprache.js puts on window. Here it hands them the German original.
const fs = require('fs');
const path = require('path');
new Function('LANG', 'WORDS', 'window', 'document', fs.readFileSync(path.join(__dirname, '../sprache.js'), 'utf8'))('de', {}, globalThis, { documentElement: {} });
