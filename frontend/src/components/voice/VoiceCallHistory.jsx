"use client";
import { useEffect, useState } from "react";
import { PhoneCall, Loader2 } from "lucide-react";

// IFE-102: call history UI. Reads /api/voice/calls when available; honest empty/error states otherwise.
export default function VoiceCallHistory() {
  const [state, setState] = useState({ loading: true, calls: [], error: "" });
  useEffect(() => {
    let live = true;
    fetch("/api/voice/calls")
      .then(async (r) => { if (!r.ok) throw new Error("unavailable"); const d = await r.json(); return d.calls || d.data || []; })
      .then((calls) => live && setState({ loading: false, calls, error: "" }))
      .catch(() => live && setState({ loading: false, calls: [], error: "Call history is not available yet. Completed voice orders will appear here with transcript, language, and Bachs payment status." }));
    return () => { live = false; };
  }, []);
  return (
    <section aria-label="Voice call history" className="rounded-2xl border border-white/[0.07] bg-white/[0.02] p-5 mt-4">
      <h2 className="font-semibold text-white text-sm flex items-center gap-2"><PhoneCall className="size-4 text-[#00D18F]" /> Voice call history</h2>
      <p className="text-xs text-zinc-500 mt-1">English, Igbo, and Yoruba calls with transcript, order outcome, Bachs payment status, and handoff state.</p>
      {state.loading ? (
        <p className="text-sm text-zinc-500 mt-4 flex items-center gap-2" role="status"><Loader2 className="size-4 animate-spin" /> Loading calls…</p>
      ) : state.error ? (
        <p className="text-sm text-zinc-500 mt-4" role="status">{state.error}</p>
      ) : state.calls.length === 0 ? (
        <p className="text-sm text-zinc-500 mt-4">No voice calls yet.</p>
      ) : (
        <ul className="divide-y divide-white/[0.05] mt-3">
          {state.calls.map((c) => (
            <li key={c.id} className="py-3 text-sm">
              <div className="flex flex-wrap gap-2 items-center text-zinc-300">
                <span className="font-medium text-white">{c.customerName || "Customer"}</span>
                <span className="text-[10px] font-bold uppercase tracking-wider px-2 py-0.5 rounded-full bg-white/5 text-zinc-400">{c.language || "en"}</span>
                <span className="text-[10px] font-bold uppercase tracking-wider px-2 py-0.5 rounded-full bg-white/5 text-zinc-400">{c.outcome || c.status || "completed"}</span>
                {c.paymentStatus && <span className="text-[10px] font-bold uppercase tracking-wider px-2 py-0.5 rounded-full bg-[#00D18F]/10 text-[#00D18F]">Bachs: {c.paymentStatus}</span>}
                {c.handoff && <span className="text-[10px] font-bold uppercase tracking-wider px-2 py-0.5 rounded-full bg-amber-500/10 text-amber-400">Handed off</span>}
              </div>
              {c.transcript && <p className="text-xs text-zinc-500 mt-1 line-clamp-2">{c.transcript}</p>}
            </li>
          ))}
        </ul>
      )}
    </section>
  );
}
