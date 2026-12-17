export function SuccessCheck() {
  return (
    <div className="animate-ec-pop-in motion-reduce:animate-none" aria-hidden="true">
      <svg viewBox="0 0 72 72" width="96" height="96">
        <circle
          className="animate-ec-draw-circle stroke-[#22c55e] [stroke-dasharray:201] [stroke-dashoffset:201] motion-reduce:animate-none motion-reduce:[stroke-dashoffset:0]"
          cx="36"
          cy="36"
          r="32"
          fill="none"
          strokeWidth="4"
        />
        <path
          className="animate-ec-draw-tick stroke-[#22c55e] [stroke-dasharray:48] [stroke-dashoffset:48] motion-reduce:animate-none motion-reduce:[stroke-dashoffset:0]"
          d="M22 37 L32 47 L52 27"
          fill="none"
          strokeWidth="5"
          strokeLinecap="round"
          strokeLinejoin="round"
        />
      </svg>
    </div>
  );
}
