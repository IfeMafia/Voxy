"use client";
import { useState } from "react";
import { Copy, Check, Share2, ExternalLink } from "lucide-react";
import { toast } from "react-hot-toast";

// IFE-87: business link, QR, WhatsApp share copy, embed + storefront preview.
export default function ShareTools({ slug, businessName }) {
  const [copied, setCopied] = useState("");
  const origin = typeof window !== "undefined" ? window.location.origin : "";
  const storefront = slug ? `${origin}/${slug}` : "";
  const chat = slug ? `${origin}/${slug}/chat` : "";
  const waCopy = `Hi! Order from ${businessName || "us"} here: ${storefront} — chat, pick your items, and pay securely with Bachs.`;
  const embed = `<iframe src="${chat}" width="400" height="600" style="border:0;border-radius:16px" title="${businessName || "Voxy"} chat"></iframe>`;
  const copy = async (key, text) => {
    try { await navigator.clipboard.writeText(text); setCopied(key); toast.success("Copied"); setTimeout(() => setCopied(""), 2000); }
    catch { toast.error("Copy failed — select and copy manually"); }
  };
  if (!slug) return <p className="text-sm text-zinc-500" role="status">Set your public URL slug first, then your share tools appear here.</p>;
  const rows = [
    ["storefront", "Storefront link", storefront],
    ["chat", "Direct chat link", chat],
    ["whatsapp", "WhatsApp share copy", waCopy],
    ["embed", "Embed code", embed],
  ];
  return (
    <div className="space-y-4">
      <div className="flex flex-col sm:flex-row gap-4">
        <img alt={`QR code for ${businessName || "storefront"}`} className="size-36 rounded-xl bg-white p-2 shrink-0" src={`https://api.qrserver.com/v1/create-qr-code/?size=240x240&data=${encodeURIComponent(storefront)}`} />
        <div className="space-y-2 min-w-0 flex-1">
          {rows.map(([key, label, value]) => (
            <div key={key}>
              <div className="text-[11px] font-semibold uppercase tracking-wider text-zinc-500">{label}</div>
              <div className="flex items-center gap-2">
                <span className="flex-1 truncate text-xs font-mono text-zinc-300 bg-white/[0.03] border border-white/[0.07] rounded-lg px-2.5 py-2">{value}</span>
                <button type="button" onClick={() => copy(key, value)} aria-label={`Copy ${label}`} className="h-8 px-2.5 rounded-lg border border-white/10 text-xs text-zinc-300 hover:text-white flex items-center gap-1">
                  {copied === key ? <Check className="size-3.5 text-[#00D18F]" /> : <Copy className="size-3.5" />} Copy
                </button>
              </div>
            </div>
          ))}
          <div className="flex flex-wrap gap-2 pt-1">
            <a href={`https://wa.me/?text=${encodeURIComponent(waCopy)}`} target="_blank" rel="noreferrer" className="h-8 px-3 rounded-lg bg-[#00D18F] text-black text-xs font-semibold flex items-center gap-1.5"><Share2 className="size-3.5" /> Share on WhatsApp</a>
            <a href={storefront} target="_blank" rel="noreferrer" className="h-8 px-3 rounded-lg border border-white/10 text-xs text-zinc-300 hover:text-white flex items-center gap-1.5"><ExternalLink className="size-3.5" /> Preview storefront</a>
          </div>
        </div>
      </div>
      <div>
        <div className="text-[11px] font-semibold uppercase tracking-wider text-zinc-500 mb-1.5">Storefront preview</div>
        <iframe title="Storefront preview" src={storefront} className="w-full h-72 rounded-xl border border-white/[0.08] bg-black" loading="lazy" />
      </div>
    </div>
  );
}
