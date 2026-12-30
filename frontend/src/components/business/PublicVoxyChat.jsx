"use client";

import React, { useState } from "react";
import Link from "next/link";
import { useRouter } from "next/navigation";
import {
  MapPin,
  MessageSquare,
  ShoppingBag,
  Clock,
  Phone,
  ArrowRight,
  ExternalLink, Search, Plus, Minus, X,
} from "lucide-react";

const DAYS = ["mon", "tue", "wed", "thu", "fri", "sat", "sun"];

function getTodayStatus(hours) {
  if (!hours) return null;
  const jsDay = new Date().getDay();
  const dayKey = DAYS[jsDay === 0 ? 6 : jsDay - 1];
  const today = hours[dayKey];
  if (!today) return null;
  if (today.closed) return { open: false };
  return { open: true, closeTime: today.close };
}

function formatPrice(kobo) {
  if (!kobo && kobo !== 0) return "";
  const amount = kobo / 100;
  return new Intl.NumberFormat("en-NG", {
    style: "currency",
    currency: "NGN",
    minimumFractionDigits: 0,
  }).format(amount);
}

export default function PublicVoxyChat({ business }) {
  const router = useRouter();
  const [searchQuery, setSearchQuery] = useState("");
  const [query, setQuery] = useState("");
  const [cat, setCat] = useState("All");
  const [cart, setCart] = useState({});
  const [cartOpen, setCartOpen] = useState(false);

  if (!business) return null;

  const {
    name,
    slug,
    logoUrl,
    description,
    category,
    address,
    hours,
    aiConfig,
    contactPhone,
    socialLinks,
    products = [],
  } = business;

  const employeeName = aiConfig?.employeeName || aiConfig?.persona || "Assistant";

  const locationStr = address
    ? typeof address === "string"
      ? address
      : [address.city, address.state].filter(Boolean).join(", ")
    : null;

  const todayStatus = getTodayStatus(hours);
  const baseChatUrl = slug ? `/${encodeURIComponent(slug)}/chat` : "#";

  const handleCustomSubmit = (e) => {
    e.preventDefault();
    if (!searchQuery.trim()) return;
    router.push(`${baseChatUrl}?msg=${encodeURIComponent(searchQuery.trim())}`);
  };

  const SUGGESTED_INTENTS = [
    { label: "Order food", query: "I would like to place an order." },
    { label: "View menu & prices", query: "Can I see your menu and prices?" },
    { label: "Delivery & hours", query: "What are your delivery options and opening hours?" },
    { label: "Talk to human staff", query: "Can I speak directly with your team?" },
  ];

  const visible=(products||[]).filter(pr=>pr.isAvailable!==false);
  const categories=["All",...new Set(visible.map(pr=>pr.category).filter(Boolean))];
  const productList=visible.filter(pr=>(cat==="All"||pr.category===cat)&&(!query||`${pr.name} ${pr.description||""}`.toLowerCase().includes(query.toLowerCase())));
  const hasProducts=visible.length>0;
  const priceKobo=pr=>pr.priceKobo?pr.priceKobo-(pr.discountKobo||0):Math.round((pr.price||0)*100);
  const soldOut=pr=>pr.stockQuantity===0;
  const cartItems=Object.entries(cart).map(([id,qty])=>({pr:visible.find(x=>String(x.id)===id),qty})).filter(x=>x.pr&&x.qty>0);
  const cartTotal=cartItems.reduce((t,x)=>t+priceKobo(x.pr)*x.qty,0);
  const setQty=(pr,qty)=>setCart(c=>({...c,[pr.id]:Math.max(0,qty)}));
  const checkoutMsg=cartItems.length?`I want to order: ${cartItems.map(x=>`${x.qty} x ${x.pr.name}`).join(", ")}. Total ${formatPrice(cartTotal)}. Please confirm and send Bachs payment link.`:"";

  return (
    <div className="min-h-screen bg-[#060709] text-zinc-100 flex flex-col font-sans selection:bg-[#00D18F]/20 selection:text-white">
      {/* Top Header Bar */}
      <header className="h-14 border-b border-white/[0.07] flex items-center justify-between px-4 sm:px-8 bg-[#08090C] sticky top-0 z-20">
        <div className="flex items-center gap-3">
          <div className="size-8 rounded-lg bg-white/[0.04] border border-white/[0.08] flex items-center justify-center overflow-hidden shrink-0">
            {logoUrl ? (
              <img src={logoUrl} alt={name} className="w-full h-full object-cover" />
            ) : (
              <span className="text-xs font-bold text-[#00D18F]">
                {(name || "B").charAt(0).toUpperCase()}
              </span>
            )}
          </div>
          <div className="flex items-center gap-2">
            <span className="text-sm font-semibold text-white tracking-tight">{name}</span>
            {category && (
              <span className="text-xs text-zinc-400 capitalize hidden sm:inline">
                • {category}
              </span>
            )}
          </div>
        </div>

        <div className="flex items-center gap-3 text-xs text-zinc-400">
          <span>Powered by <span className="text-zinc-300 font-medium">Voxy</span></span>
        </div>
      </header>

      {/* Main Storefront Workspace — Wide desktop grid matching Dashboard layout */}
      {todayStatus&&!todayStatus.open&&<div role="status" className="mx-auto mt-4 w-full max-w-5xl px-4 sm:px-6"><p className="rounded-xl border border-amber-500/30 bg-amber-500/10 px-4 py-3 text-xs text-amber-300">Closed today. You can browse the menu and message {employeeName}, orders confirm when we reopen.</p></div>}
      <main className="flex-1 max-w-5xl w-full mx-auto px-4 sm:px-6 py-6 sm:py-8 space-y-6">
        <div className="grid grid-cols-1 lg:grid-cols-12 gap-6 items-start">
          
          {/* Left Column: Business Profile & Context Card */}
          <div className="lg:col-span-5 space-y-4">
            <div className="p-6 rounded-2xl border border-white/[0.07] bg-white/[0.02] space-y-5">
              <div className="flex items-center gap-4">
                <div className="size-16 rounded-2xl bg-white/[0.04] border border-white/[0.08] flex items-center justify-center overflow-hidden shrink-0">
                  {logoUrl ? (
                    <img src={logoUrl} alt={name} className="w-full h-full object-cover" />
                  ) : (
                    <span className="text-xl font-bold text-[#00D18F]">
                      {(name || "B").charAt(0).toUpperCase()}
                    </span>
                  )}
                </div>
                <div className="min-w-0">
                  <h1 className="text-xl font-bold text-white tracking-tight truncate">
                    {name}
                  </h1>
                  <p className="text-xs text-[#00D18F] font-medium">
                    {employeeName} · Assistant
                  </p>
                </div>
              </div>

              {description && (
                <p className="text-xs text-zinc-400 leading-relaxed">
                  {description}
                </p>
              )}

              <div className="space-y-2.5 pt-2 border-t border-white/[0.06] text-xs text-zinc-400">
                {locationStr && (
                  <div className="flex items-start gap-2">
                    <MapPin className="size-4 text-zinc-500 shrink-0 mt-0.5" />
                    <span>{locationStr}</span>
                  </div>
                )}
                {hours&&<ul className="space-y-1">{DAYS.map(d=>hours[d]&&<li key={d} className="flex justify-between capitalize"><span>{d}</span><span>{hours[d].closed?"Closed":`${hours[d].open||""} - ${hours[d].close||""}`}</span></li>)}</ul>}
                {todayStatus && (
                  <div className="flex items-start gap-2">
                    <Clock className="size-4 text-zinc-500 shrink-0 mt-0.5" />
                    <span>
                      {todayStatus.open ? `Open today • Closes ${todayStatus.closeTime}` : "Closed today"}
                    </span>
                  </div>
                )}
              </div>
            </div>

            {/* Direct Human Staff Contact */}
            {(socialLinks?.whatsapp || contactPhone) && (
              <div className="p-4 rounded-2xl border border-white/[0.07] bg-white/[0.02] flex items-center justify-between text-xs text-zinc-400">
                <span>Prefer human staff?</span>
                {socialLinks?.whatsapp ? (
                  <a
                    href={`https://wa.me/${socialLinks.whatsapp.replace(/\D/g, "")}`}
                    target="_blank"
                    rel="noreferrer"
                    className="text-xs font-semibold text-[#00D18F] hover:underline flex items-center gap-1"
                  >
                    WhatsApp <ExternalLink className="size-3" />
                  </a>
                ) : (
                  <a
                    href={`tel:${contactPhone}`}
                    className="text-xs font-semibold text-[#00D18F] hover:underline flex items-center gap-1"
                  >
                    Call Store <Phone className="size-3" />
                  </a>
                )}
              </div>
            )}
          </div>

          {/* Right Column: Instant Action & Storefront Area */}
          <div className="lg:col-span-7 space-y-6">
            
            {/* Primary Actions & Input Launcher Box */}
            <div className="p-6 rounded-2xl border border-white/[0.07] bg-white/[0.02] space-y-5">
              <div>
                <h2 className="text-base font-semibold text-white">How can we help you?</h2>
                <p className="text-xs text-zinc-400 mt-0.5">Select a topic or type your question below to start chatting with {employeeName}.</p>
              </div>

              {/* Suggested Intent Actions */}
              <div className="grid grid-cols-1 sm:grid-cols-2 gap-2.5">
                {SUGGESTED_INTENTS.map((intent, idx) => (
                  <Link
                    key={idx}
                    href={`${baseChatUrl}?msg=${encodeURIComponent(intent.query)}`}
                    className="p-3.5 rounded-xl border border-white/[0.07] bg-white/[0.02] hover:bg-white/[0.05] hover:border-white/[0.15] text-xs text-zinc-200 hover:text-white flex items-center justify-between transition-colors"
                  >
                    <span>{intent.label}</span>
                    <ArrowRight className="size-3.5 text-zinc-400" />
                  </Link>
                ))}
              </div>

              {/* Input Launcher */}
              <form onSubmit={handleCustomSubmit} className="pt-1">
                <div className="relative flex items-center">
                  <input
                    type="text"
                    value={searchQuery}
                    onChange={(e) => setSearchQuery(e.target.value)}
                    placeholder={`Ask ${employeeName} anything...`}
                    className="w-full h-11 bg-white/[0.03] border border-white/[0.08] rounded-xl pl-4 pr-24 text-xs text-white placeholder:text-zinc-500 focus:outline-none focus:border-white/20 transition-colors"
                  />
                  <button
                    type="submit"
                    className="absolute right-1.5 h-8 px-3 rounded-lg bg-[#00D18F] text-black font-semibold text-xs flex items-center justify-center hover:bg-[#00D18F]/90 transition-colors"
                  >
                    Start
                  </button>
                </div>
              </form>

              {/* Primary Chat Launcher Button */}
              <Link
                href={baseChatUrl}
                className="w-full h-11 rounded-xl bg-white text-black font-semibold text-xs flex items-center justify-center gap-2 hover:bg-zinc-100 transition-colors"
              >
                <MessageSquare className="size-4" />
                <span>Start Conversation Workspace</span>
              </Link>
            </div>

            {/* Catalogue Highlights */}
            {hasProducts && (
              <div className="space-y-3">
                <div className="flex items-center justify-between px-1">
                  <h3 className="text-xs font-semibold text-zinc-400 uppercase tracking-wider flex items-center gap-1.5">
                    <ShoppingBag className="size-3.5 text-zinc-400" />
                    Menu ({productList.length})
                  </h3>
                  <button onClick={()=>setCartOpen(true)} className="text-xs text-[#00D18F] font-semibold min-h-11">Cart ({cartItems.reduce((t,x)=>t+x.qty,0)})</button>
                </div>

                <label className="relative block"><Search className="size-4 absolute left-3 top-1/2 -translate-y-1/2 text-zinc-500"/><input aria-label="Search menu" value={query} onChange={e=>setQuery(e.target.value)} placeholder="Search menu" className="voxy-input w-full pl-9 pr-3 text-xs"/></label>
                {categories.length>1&&<div className="flex gap-2 flex-wrap">{categories.map(c=><button key={c} onClick={()=>setCat(c)} aria-pressed={cat===c} className={`min-h-11 px-3 rounded-full text-xs border ${cat===c?"bg-[#00D18F] text-black border-[#00D18F]":"border-white/10 text-zinc-300"}`}>{c}</button>)}</div>}
                {productList.length===0?<p className="text-xs text-zinc-400 p-4 border border-white/[0.07] rounded-xl">No items match. Try another search.</p>:
                <div className="grid grid-cols-2 sm:grid-cols-3 gap-3">
                  {productList.map((product) => {
                    const price = product.priceKobo
                      ? formatPrice(product.priceKobo - (product.discountKobo || 0))
                      : product.price
                      ? `₦${Number(product.price).toLocaleString()}`
                      : null;

                    return (
                      <article key={product.id} className="p-3 rounded-xl border border-white/[0.07] bg-white/[0.02] flex flex-col justify-between">
                        <div>
                          {product.imageUrl ? (
                            <div className="w-full aspect-square rounded-lg overflow-hidden mb-2 bg-black/40">
                              <img
                                src={product.imageUrl}
                                alt={product.name}
                                className="w-full h-full object-cover"
                              />
                            </div>
                          ) : (
                            <div className="w-full aspect-square rounded-lg bg-white/[0.03] border border-white/[0.05] flex items-center justify-center mb-2">
                              <ShoppingBag className="size-5 text-zinc-500" />
                            </div>
                          )}
                          <div className="text-xs font-medium text-zinc-200 truncate">
                            {product.name}
                          </div>
                        </div>
                        {price && <div className="text-xs font-semibold text-[#00D18F] mt-1.5 tabular-nums">{price}</div>}
                        {soldOut(product)?<span className="mt-2 text-xs font-semibold text-red-400">Sold out</span>:<button onClick={()=>setQty(product,(cart[product.id]||0)+1)} className="mt-2 min-h-11 rounded-lg bg-[#00D18F] text-black text-xs font-semibold flex items-center justify-center gap-1"><Plus className="size-3.5"/>Add{cart[product.id]?` (${cart[product.id]})`:""}</button>}
                      </article>
                    );
                  })}
                </div>}
              </div>
            )}
            {!hasProducts&&<p className="text-xs text-zinc-400 p-4 border border-white/[0.07] rounded-xl">Menu coming soon. Message {employeeName} to ask what is available.</p>}
          </div>
        </div>
      </main>

      {cartOpen&&<div className="fixed inset-0 z-30 bg-black/70" onClick={()=>setCartOpen(false)}><aside aria-label="Cart" className="absolute right-0 top-0 h-full w-full max-w-sm bg-[#0a0a0a] border-l border-white/10 p-5 space-y-4 overflow-y-auto" onClick={e=>e.stopPropagation()}>
        <div className="flex justify-between items-center"><h2 className="font-semibold">Your cart</h2><button aria-label="Close cart" onClick={()=>setCartOpen(false)} className="min-h-11 min-w-11 flex items-center justify-center"><X className="size-5"/></button></div>
        {cartItems.length===0?<p className="text-sm text-zinc-400">Cart is empty.</p>:cartItems.map(({pr,qty})=><div key={pr.id} className="flex justify-between gap-3 text-sm"><span>{pr.name}<br/><span className="text-[#00D18F]">{formatPrice(priceKobo(pr)*qty)}</span></span><span className="flex items-center gap-2"><button aria-label={`Remove one ${pr.name}`} onClick={()=>setQty(pr,qty-1)} className="min-h-11 min-w-11 border border-white/10 rounded-lg flex items-center justify-center"><Minus className="size-4"/></button>{qty}<button aria-label={`Add one ${pr.name}`} onClick={()=>setQty(pr,qty+1)} className="min-h-11 min-w-11 border border-white/10 rounded-lg flex items-center justify-center"><Plus className="size-4"/></button></span></div>)}
        {cartItems.length>0&&<><p className="flex justify-between font-semibold"><span>Total</span><span>{formatPrice(cartTotal)}</span></p><Link href={`${baseChatUrl}?msg=${encodeURIComponent(checkoutMsg)}`} className="min-h-11 rounded-xl bg-[#00D18F] text-black font-semibold text-sm flex items-center justify-center">Confirm order in chat</Link><p className="text-xs text-zinc-500">Payment via Bachs after {name} confirms your order.</p></>}
      </aside></div>}
      {/* Quiet Footer */}
      <footer className="py-4 border-t border-white/[0.06] text-center text-xs text-zinc-400">
        <p>Verified business powered by <strong className="text-zinc-300 font-medium">Voxy</strong></p>
      </footer>
    </div>
  );
}


