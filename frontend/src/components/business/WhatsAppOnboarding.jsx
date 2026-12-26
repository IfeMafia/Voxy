"use client";
import { useState } from "react";
import { MessageCircle, CheckCircle2, AlertCircle, Send } from "lucide-react";

// IFE-85: connect number, status, test message, template/help copy.
// Status is derived from the saved number; live Meta connection state needs backend (noted in UI).
export default function WhatsAppOnboarding({ value, onChange }) {
  const cfg = value || {};
  const [testState, setTestState] = useState("");
  const number = (cfg.whatsappNumber || "").replace(/[^\d+]/g, "");
  const valid = /^\+?\d{10,15}$/.test(number);
  const status = cfg.whatsappStatus || (valid ? "number_saved" : "not_connected");
  const set = (k, v) => onChange({ ...cfg, [k]: v });
  const test = () => {
    if (!valid) { setTestState("Enter a valid WhatsApp number first (country code + number)."); return; }
    setTestState("Opening WhatsApp with a test message. Send it to confirm this number receives messages, then mark the test as passed.");
    window.open(`https://wa.me/${number.replace("+", "")}?text=${encodeURIComponent(cfg.whatsappTemplate || "Hi! This is a Voxy test message. Reply to confirm you received it.")}`, "_blank", "noreferrer");
  };
  const input = "w-full bg-black border border-white/[0.09] rounded-lg px-3 py-2.5 text-sm text-white placeholder:text-zinc-600 focus:outline-none focus:border-[#00D18F]/50";
  return (
    <div className="space-y-4">
      <div className="flex items-center gap-2" role="status" aria-live="polite">
        {valid ? <CheckCircle2 className="size-4 text-[#00D18F]" /> : <AlertCircle className="size-4 text-amber-400" />}
        <span className="text-sm text-zinc-300">
          {status === "test_passed" ? "Test message confirmed" : valid ? "Number saved — send a test message to confirm" : "Not connected yet"}
        </span>
        <span className="text-[10px] font-bold uppercase tracking-wider px-2 py-0.5 rounded-full bg-white/5 text-zinc-400">{status.replace(/_/g, " ")}</span>
      </div>
      <div>
        <label htmlFor="wa-number" className="block text-xs font-medium text-zinc-300 mb-1.5">WhatsApp business number</label>
        <input id="wa-number" type="tel" autoComplete="tel" value={cfg.whatsappNumber || ""} onChange={(e) => set("whatsappNumber", e.target.value)} placeholder="+2348012345678" className={input} aria-invalid={!!cfg.whatsappNumber && !valid} />
        <p className="text-[11px] text-zinc-600 mt-1">Use the number customers already message. Include country code, no spaces needed.</p>
        {!!cfg.whatsappNumber && !valid && <p className="text-[11px] text-amber-400 mt-1" role="alert">That number looks incomplete. Check the country code and digits.</p>}
      </div>
      <div>
        <label htmlFor="wa-template" className="block text-xs font-medium text-zinc-300 mb-1.5">Greeting / template message</label>
        <textarea id="wa-template" rows={3} value={cfg.whatsappTemplate || ""} onChange={(e) => set("whatsappTemplate", e.target.value)} placeholder="Hi! Welcome. Tell me what you would like to order and I will help you pay securely with Bachs." className={input + " resize-none"} />
        <p className="text-[11px] text-zinc-600 mt-1">Voxy only notifies you after a Bachs payment is confirmed, and hands off to you when it is unsure.</p>
      </div>
      <div className="flex flex-wrap gap-2">
        <button type="button" onClick={test} className="h-9 px-3 rounded-lg bg-[#00D18F] text-black text-xs font-semibold flex items-center gap-1.5"><Send className="size-3.5" /> Send test message</button>
        <button type="button" disabled={!valid} onClick={() => { set("whatsappStatus", "test_passed"); setTestState("Marked as passed. Save settings to keep this status."); }} className="h-9 px-3 rounded-lg border border-white/10 text-xs text-zinc-300 hover:text-white disabled:opacity-40 flex items-center gap-1.5"><MessageCircle className="size-3.5" /> Mark test passed</button>
      </div>
      {testState && <p className="text-xs text-zinc-400" role="status">{testState}</p>}
      <p className="text-[11px] text-zinc-600">Full WhatsApp Business API connection (webhooks, templates approval) is completed with the Voxy team. This screen saves your number, greeting, and test result.</p>
    </div>
  );
}
