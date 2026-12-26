import { AlertCircle, Inbox, Loader2 } from "lucide-react";
export function LoadingState({label="Loading…"}){return <div role="status" className="voxy-state"><Loader2 className="size-5 animate-spin text-[#00D18F]"/><p>{label}</p></div>}
export function EmptyState({title,body,action}){return <div className="voxy-state"><Inbox className="size-8 text-zinc-700"/><h3>{title}</h3>{body&&<p>{body}</p>}{action}</div>}
export function ErrorState({title="Something went wrong",body,onRetry}){return <div role="alert" className="voxy-state voxy-state-error"><AlertCircle className="size-8 text-red-400"/><h3>{title}</h3>{body&&<p>{body}</p>}{onRetry&&<button className="voxy-btn voxy-btn-ghost" onClick={onRetry}>Try again</button>}</div>}
