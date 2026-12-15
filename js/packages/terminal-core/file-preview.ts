import hljs from 'highlight.js/lib/core';
import javascript from 'highlight.js/lib/languages/javascript';
import typescript from 'highlight.js/lib/languages/typescript';
import go from 'highlight.js/lib/languages/go';
import rust from 'highlight.js/lib/languages/rust';
import python from 'highlight.js/lib/languages/python';
import json from 'highlight.js/lib/languages/json';
import bash from 'highlight.js/lib/languages/bash';
import yaml from 'highlight.js/lib/languages/yaml';
import css from 'highlight.js/lib/languages/css';
import xml from 'highlight.js/lib/languages/xml';
for (const [name, language] of Object.entries({
    javascript,
    typescript,
    go,
    rust,
    python,
    json,
    bash,
    yaml,
    css,
    xml,
}))
    hljs.registerLanguage(name, language);
export function highlight(line: string, lang: string) {
    if (!hljs.getLanguage(lang) || line.length > 2048) return;
    return hljs.highlight(line, { language: lang, ignoreIllegals: true }).value;
}

// Inspect ID3v2 APIC in the first bounded block only. Ignore complex tags.
export function artwork(data: Uint8Array) {
    const tag = (i: number, n: number) => String.fromCharCode(...data.subarray(i, i + n));
    if (tag(0, 3) !== 'ID3' || ![3, 4].includes(data[3]) || data[5]) return;
    for (let i = 10; i + 10 < data.length; ) {
        const len = data.subarray(i + 4, i + 8).reduce((n, b) => n * (data[3] === 4 ? 128 : 256) + b, 0);
        const end = i + 10 + len;
        if (!len || end > data.length) return;
        if (tag(i, 4) === 'APIC') {
            for (let j = i + 11; j + 4 <= end; j++) {
                const mime = tag(j, 3) === '\xff\xd8\xff' ? 'image/jpeg' : tag(j, 4) === '\x89PNG' ? 'image/png' : '';
                if (mime) return new Blob([data.slice(j, end)], { type: mime });
            }
        }
        i = end;
    }
}
