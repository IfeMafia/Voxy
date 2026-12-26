// IFE-104 single source for JS-side token values (mirror of globals.css :root)
export const tokens={primary:"#00D18F",background:"#000000",surface:"#0a0a0a",surface2:"#111111",text:"#ffffff",muted:"#94a3b8",border:"rgba(255,255,255,0.08)",success:"#00D18F",warning:"#f59e0b",danger:"#ef4444",info:"#38bdf8",radius:{sm:8,md:12,lg:16,xl:24},spacing:{xs:4,sm:8,md:16,lg:24,xl:32}};
export const formatNGNFromKobo=(kobo)=>new Intl.NumberFormat("en-NG",{style:"currency",currency:"NGN",minimumFractionDigits:0}).format((kobo||0)/100);
