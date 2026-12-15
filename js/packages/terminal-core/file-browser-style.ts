export const css = `
.gfb{
 --base:#fff;--ink:#23252b;--quiet:#64666d;--line:#0002;--wash:#0000000b;--glass:#f4f5f8ec;--accent:#096bdc;--code:#8140a6;--string:#aa3428;
 color-scheme:light;container-type:inline-size;position:fixed;inset:0;margin:auto;width:min(1160px,94vw);height:min(800px,88dvh);max-width:100vw;max-height:100dvh;min-width:min(540px,100vw);min-height:min(340px,100dvh);
 border:1px solid var(--line);padding:0;border-radius:14px;overflow:hidden;resize:both;box-shadow:0 24px 80px #0006,0 2px 9px #0003;background:var(--glass);backdrop-filter:blur(28px) saturate(155%);color:var(--ink);font:13px/1.42 -apple-system,BlinkMacSystemFont,"Segoe UI",system-ui,sans-serif;text-align:left;user-select:none}
@media(prefers-color-scheme:dark){.gfb{color-scheme:dark;--base:#212123;--ink:#f4f4f5;--quiet:#b2b3bb;--line:#ffffff21;--wash:#ffffff11;--glass:#303033ed;--accent:#1675db;--code:#df9fff;--string:#ffab99}}
.gfb::backdrop{background:#10111838}
.gfb[open],.gfb .pane,.gfb .browser,.gfb .work{display:flex;flex-direction:column}
.gfb[open]{flex-direction:row}
.gfb *{box-sizing:border-box}
.gfb [hidden]{display:none!important}
.gfb button,.gfb input,.gfb select{color:inherit;font:inherit;border:0;background:transparent;border-radius:6px;min-height:30px;padding:4px 7px;flex:none}
.gfb button{cursor:pointer;display:flex;gap:7px;align-items:center;justify-content:center;white-space:nowrap}
.gfb button:enabled:hover,.gfb [aria-pressed=true],.gfb input,.gfb select,.gfb .item:nth-child(even){background:var(--wash)}
.gfb button:disabled{opacity:.36;cursor:default}
.gfb :focus-visible{outline:2px solid #42a1ff;outline-offset:-2px}
.gfb svg.sym{display:block;flex:none;width:17px;height:17px;fill:none;stroke:currentColor;stroke-width:1.8;stroke-linecap:round;stroke-linejoin:round}
.gfb .lights{display:flex;gap:8px;padding:0 13px;align-items:center;height:50px;flex:none}
.gfb .lights button{padding:0;width:13px;height:13px;min-height:0;border-radius:100%;box-shadow:inset 0 0 0 1px #0002;font:bold 11px/1 sans-serif;color:transparent}
.gfb .lights:hover button,.gfb .lights button:focus-visible{color:#0009}
.gfb button.red{background:#ff5f57!important}.gfb button.yellow{background:#ffbd2e!important}.gfb button.green{background:#28c840!important}
.gfb header,.gfb footer,.gfb .tools,.gfb .bar,.gfb .crumbs,.gfb .modes{display:flex;align-items:center;gap:2px;min-width:0;flex:none}
.gfb header,.gfb .bar{height:51px;padding:0 10px 0 4px;border-bottom:1px solid var(--line);touch-action:none}
.gfb header input{width:clamp(85px,14cqw,180px);margin-left:5px;border:1px solid var(--line)}
.gfb .title,.gfb .caption,.gfb .item span,.gfb aside span,.gfb .path{overflow:hidden;text-overflow:ellipsis;white-space:nowrap;min-width:0}
.gfb .title,.gfb .caption{flex:1;padding:0 6px}
.gfb .title{font-size:14px;font-weight:600}
.gfb aside{width:190px;overflow:auto;padding:12px 10px;flex:none;border-right:1px solid var(--line)}
.gfb aside small{display:block;margin:12px 9px 5px;color:var(--quiet);font-weight:600}
.gfb aside button{justify-content:flex-start;width:100%;padding-left:10px}
.gfb aside svg{color:#1886ff}
.gfb main,.gfb .work,.gfb .pane,.gfb .browser,.gfb .columns-area,.gfb nav{min-height:0;min-width:0;flex:1}
.gfb main,.gfb .columns-area{display:flex;background:var(--base)}
.gfb .columns-area{overflow:auto}
.gfb .browser{position:relative;min-width:min(100%,230px)}
.gfb nav,.gfb .ancestor{overflow:auto;padding:5px;position:relative;overscroll-behavior:contain}
.gfb .ancestor{width:clamp(110px,14cqw,170px);flex:none;border-right:1px solid var(--line)}
.gfb .item,.gfb .headings{width:100%;justify-content:flex-start;text-align:left;gap:7px;display:flex;align-items:center;height:32px;padding:0 7px}
.gfb .item span{flex:1}
.gfb .item .folder{fill:#68c9fa;stroke:#3aa9e4}
.gfb .item .doc{color:var(--quiet)}
.gfb .item .audio{color:#d44765}.gfb .item .video{color:#8062c4}.gfb .item .image{color:#129d86}
.gfb .item i{margin-left:auto;font:19px sans-serif;font-style:normal;padding:4px 7px;cursor:pointer}
.gfb .item.current,.gfb .item.current:hover{background:var(--accent);color:#fff}
.gfb .item small,.gfb .headings button{width:16%;overflow:hidden;text-overflow:ellipsis;font-size:12px}
.gfb .headings{border-bottom:1px solid var(--line);color:var(--quiet);flex:none}
.gfb .headings button{justify-content:start}
.gfb .headings button:first-child{flex:1}
.gfb .item small:first-of-type,.gfb .headings button:nth-child(2){width:28%}
.gfb .sheet{position:relative}
.gfb .sheet>.item{position:absolute}
.gfb:is([data-view=grid],[data-view=gallery]) nav .item{flex-direction:column;justify-content:center;padding:6px;gap:5px;background:transparent}
.gfb:is([data-view=grid],[data-view=gallery]) nav .item span{flex:none;max-width:100%;padding:1px 5px;border-radius:4px}
.gfb:is([data-view=grid],[data-view=gallery]) nav .item.current{background:var(--wash);color:inherit}
.gfb:is([data-view=grid],[data-view=gallery]) nav .current span{background:var(--accent);color:white}
.gfb .item .thumb{background:center/contain no-repeat;width:var(--icon);height:var(--icon);display:grid;place-items:center}
.gfb .thumb .sym{width:82%;height:82%;stroke-width:1.15;background:none!important}
.gfb .thumb.loaded svg{display:none}
.gfb .marquee{position:absolute;pointer-events:none;background:#008aff22;border:1px solid var(--accent)}
.gfb .split{width:5px;cursor:col-resize;touch-action:none;border-left:1px solid var(--line)}
.gfb .split:hover{background:#71adfa}
.gfb .pane{flex:0 0 clamp(240px,var(--rail,43%),70%);background:var(--base);overflow:hidden}
.gfb[data-view=gallery] main{flex-direction:column-reverse}
.gfb[data-view=gallery] .pane{flex:1}
.gfb[data-view=gallery] .columns-area{flex:0 0 calc(var(--icon) + 68px);border-top:1px solid var(--line)}
.gfb[data-view=gallery] .split,.gfb .bar,.gfb .mobile-back,.gfb.hide-side aside{display:none}
.gfb .meta{padding:8px 14px;overflow-wrap:anywhere;max-height:34%;overflow:auto;color:var(--quiet);border-top:1px solid var(--line);white-space:pre-wrap;user-select:text}
.gfb .meta:empty{display:none}
.gfb .preview{flex:1;min-height:0;display:flex;flex-direction:column;align-items:center;justify-content:center;overflow:auto;color:var(--quiet);overflow-wrap:anywhere;padding:8px}
.gfb .preview>svg.sym{width:82px;height:82px;stroke-width:1;color:#479de9}
.gfb .canvas{container-type:size;width:100%;height:100%;display:grid;place-items:center;overflow:hidden;grid-template-columns:minmax(0,1fr);grid-template-rows:minmax(0,1fr);cursor:grab}
.gfb .canvas img,.gfb video{max-width:100%;max-height:100%;object-fit:contain}
.gfb audio{width:min(95%,500px);flex:none}
.gfb .cover{max-width:65%;max-height:58%;margin-bottom:15px;border-radius:8px}
.gfb iframe{width:100%;height:100%;border:none}
.gfb .tools{justify-content:safe center;padding:5px;overflow:auto}
.gfb .tools:empty{display:none}
.gfb .tools input{width:110px}
.gfb .preview .doc{height:100%;width:100%;overflow:auto;padding:12px 15px;color:var(--ink);user-select:text}
.gfb .doc pre,.gfb .doc code{background:var(--wash);white-space:pre-wrap;tab-size:4}
.gfb .doc pre{padding:12px}
.gfb .doc ol.source{font:13px/1.55 ui-monospace,monospace;white-space:pre-wrap;tab-size:4;padding-left:4em}
.gfb li::marker,.gfb .hljs-comment{color:var(--quiet)}
.gfb .hljs-keyword,.gfb .hljs-number,.gfb .hljs-title{color:var(--code)}
.gfb .hljs-string,.gfb .hljs-attr{color:var(--string)}
.gfb .match{background:#ffcd4955}
.gfb .crumbs,.gfb footer{border-top:1px solid var(--line);color:var(--quiet);font-size:12px;padding:2px 12px}
.gfb .crumbs{overflow:auto;white-space:nowrap}
.gfb .path{display:flex;flex:none;align-items:center;overflow:visible}.gfb .path span{opacity:.55}
.gfb footer input{width:92px}
.gfb .menu{position:absolute;z-index:8;border-radius:10px;padding:5px;border:1px solid var(--line);background:var(--glass);backdrop-filter:blur(24px);box-shadow:0 6px 26px #0003;max-height:88%;max-width:96%;overflow:auto}
.gfb .menu button{width:100%;justify-content:start}
.gfb .menu button:hover{background:var(--accent);color:white}
.gfb.quick .pane{position:absolute;inset:3%;z-index:6;border-radius:12px;box-shadow:0 0 0 200vmax #0005,0 14px 50px #0005;animation:gfb-open .16s ease-out}
.gfb.quick .pane:focus{outline:none}
.gfb.quick .bar{display:flex;padding:8px;background:var(--wash)}
.gfb.drop{outline:3px solid var(--accent);outline-offset:-5px}
@keyframes gfb-open{from{opacity:0;transform:scale(.92)}}
@media(prefers-reduced-motion:reduce){.gfb.quick .pane{animation:none}}
.gfb.max{inset:0!important;width:100vw!important;height:100dvh!important;resize:none;border-radius:0}
@container(max-width:970px){
.gfb aside{display:none}.gfb.reveal aside{display:block;position:absolute;z-index:4;top:51px;bottom:0;background:var(--base)}
.gfb header .extra,.gfb .item small:last-child,.gfb .headings button:last-child{display:none}
}
@container(max-width:720px){
.gfb .ancestor,.gfb .split,.gfb:not(.selected) .pane,.gfb.selected .columns-area,.gfb.selected header>*:not(.lights,.title,.mobile-back,.actions),.gfb .lights :is(.yellow,.green){display:none}
.gfb .pane{flex:1}
.gfb .mobile-back{display:flex}
.gfb:not(.selected) .mobile-back{display:none}
.gfb .lights{padding:0 6px}
.gfb .lights button.red{width:22px;height:22px;color:#491411;font-size:15px}
.gfb header{padding:0 6px;flex-wrap:wrap;height:auto;min-height:48px;align-content:center}
.gfb header .modes{order:9;flex:none;min-width:130px}
.gfb header input{flex:1;order:10;width:90px;margin:3px 0;min-width:70px}
.gfb header .title{min-width:calc(100% - 240px)}
.gfb .item,.gfb .menu button{min-height:42px}
.gfb .crumbs,.gfb footer{padding:3px 6px}
.gfb footer{padding-bottom:max(4px,env(safe-area-inset-bottom))}
.gfb.quick .pane{inset:0;border-radius:0}
.gfb[data-view=gallery] .columns-area{flex:1}
}
@media(max-width:740px){.gfb{width:100vw;height:100dvh;border:0;border-radius:0;resize:none}}
`;
