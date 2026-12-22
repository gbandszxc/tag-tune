package desktop

import "github.com/egoist/mygo/ui"

var mark = ui.MustParseSVG([]byte(`<svg xmlns="http://www.w3.org/2000/svg" viewBox="0 0 128 128" width="128" height="128">
<defs>
<linearGradient id="body" x1="0" y1="0" x2="0.8" y2="1"><stop offset="0" stop-color="#40d8be"/><stop offset="1" stop-color="#067e9e"/></linearGradient>
<linearGradient id="disc" x1="0.1" y1="0" x2="0.8" y2="1"><stop offset="0" stop-color="#46556e"/><stop offset="0.45" stop-color="#182438"/><stop offset="1" stop-color="#0c172e"/></linearGradient>
</defs>
<rect x="10" y="10" width="108" height="108" rx="26" fill="url(#body)"/>
<circle cx="65" cy="66" r="43" fill="#005166" opacity=".4"/>
<circle cx="64" cy="63" r="43" fill="url(#disc)"/>
<g fill="none" stroke="#bbf8ef" stroke-width="1" opacity=".26">
<circle cx="64" cy="63" r="37"/><circle cx="64" cy="63" r="32"/><circle cx="64" cy="63" r="27"/>
</g>
<circle cx="64" cy="63" r="19" fill="#4adbc6"/>
<circle cx="64" cy="63" r="5" fill="#182438"/>
<path d="M66 79 L84 61 Q86 59 90 59 L105 59 Q111 59 111 65 L111 81 Q111 84 109 86 L85 110 Q81 114 77 110 L59 92 Q55 88 59 85 Z" fill="#012537" opacity=".3"/>
<path d="M62 79 L83 58 Q85 56 89 56 L104 56 Q110 56 110 62 L110 78 Q110 81 108 83 L84 107 Q80 111 76 107 L58 89 Q54 85 58 82 Z" fill="#f8ffff"/>
<circle cx="99" cy="67" r="4.6" fill="#147e89"/>
<path d="M73 81 L83 91 M79 75 L89 85" fill="none" stroke="#127f89" stroke-width="3.2" stroke-linecap="round"/>
</svg>`))
