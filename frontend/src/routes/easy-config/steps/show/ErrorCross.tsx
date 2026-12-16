export function ErrorCross() {
  return (
    <div className="animate-ec-pop-in motion-reduce:animate-none" aria-hidden="true">
      <svg viewBox="0 0 72 72" width="96" height="96">
        <circle
          className="animate-ec-draw-circle stroke-[#ef4444] [stroke-dasharray:201] [stroke-dashoffset:201] motion-reduce:animate-none motion-reduce:[stroke-dashoffset:0]"
          cx="36"
          cy="36"
          r="32"
          fill="none"
          strokeWidth="4"
        />
        <path
          className="animate-ec-draw-cross stroke-[#ef4444] [stroke-dasharray:36] [stroke-dashoffset:36] motion-reduce:animate-none motion-reduce:[stroke-dashoffset:0]"
          d="M24 24 L48 48"
          fill="none"
          strokeWidth="5"
          strokeLinecap="round"
        />
        <path
          className="animate-ec-draw-cross-alt stroke-[#ef4444] [stroke-dasharray:36] [stroke-dashoffset:36] motion-reduce:animate-none motion-reduce:[stroke-dashoffset:0]"
          d="M48 24 L24 48"
          fill="none"
          strokeWidth="5"
          strokeLinecap="round"
        />
      </svg>
    </div>
  );
}
