export function AIIcon({ className = '', size = 18, 'aria-hidden': ariaHidden = true }) {
  return (
    <svg
      width={size}
      height={size}
      viewBox="0 0 24 24"
      fill="none"
      xmlns="http://www.w3.org/2000/svg"
      className={className}
      aria-hidden={ariaHidden}
    >
      <path
        d="M12 2.75L19.25 6.6V12c0 4.35-2.7 7.28-7.25 9.25C7.45 19.28 4.75 16.35 4.75 12V6.6L12 2.75Z"
        stroke="currentColor"
        strokeWidth="1.65"
        strokeLinejoin="round"
      />
      <path
        d="M8 10.25H10.2L12 12L13.8 10.25H16M12 12V15.75M12 15.75H9.5M12 15.75H14.5"
        stroke="currentColor"
        strokeWidth="1.65"
        strokeLinecap="round"
        strokeLinejoin="round"
      />
      <circle cx="8" cy="10.25" r="1" fill="currentColor" />
      <circle cx="16" cy="10.25" r="1" fill="currentColor" />
      <circle cx="9.5" cy="15.75" r="1" fill="currentColor" />
      <circle cx="14.5" cy="15.75" r="1" fill="currentColor" />
      <circle
        cx="12"
        cy="12"
        r="1.25"
        fill="currentColor"
      />
    </svg>
  )
}
