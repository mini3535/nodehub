<template>
  <svg
    class="empty-output"
    viewBox="0 0 224 140"
    fill="none"
    aria-hidden="true"
    xmlns="http://www.w3.org/2000/svg"
  >
    <defs>
      <linearGradient id="sheet-face" x1="0.25" y1="0" x2="0.8" y2="1">
        <stop stop-color="var(--paper)" />
        <stop offset="1" stop-color="var(--soft)" />
      </linearGradient>
      <linearGradient id="sheet-tag" x2="0.8" y2="1">
        <stop stop-color="var(--illus-bright)" />
        <stop offset="1" stop-color="var(--primary)" />
      </linearGradient>
      <pattern id="dot-matrix" width="12" height="12" patternUnits="userSpaceOnUse">
        <circle cx="6" cy="6" r="1.05" fill="currentColor" opacity=".19" />
      </pattern>
      <radialGradient id="sheet-shade">
        <stop stop-color="currentColor" stop-opacity=".14" />
        <stop offset="1" stop-color="currentColor" stop-opacity="0" />
      </radialGradient>
    </defs>
    <ellipse cx="112" cy="126" rx="74" ry="12" fill="url(#sheet-shade)" />
    <rect x="11" y="24" width="202" height="88" rx="42" fill="url(#dot-matrix)" />
    <path
      d="M32 81H52Q60 81 60 73V55Q60 47 68 47H102M124 82H162Q171 82 171 73V59Q171 51 181 51H193"
      stroke="currentColor"
      stroke-opacity=".48"
      stroke-dasharray="3 4"
      stroke-width="1.6"
      stroke-linecap="round"
    />
    <g fill="var(--paper)" stroke="currentColor" stroke-width="2">
      <circle cx="31" cy="81" r="4.2" />
      <circle cx="194" cy="51" r="4.2" />
    </g>
    <rect
      x="79"
      y="26"
      width="75"
      height="92"
      rx="10"
      fill="var(--soft)"
      stroke="currentColor"
      stroke-opacity=".4"
      stroke-width="1.5"
      transform="rotate(11 116 72)"
    />
    <g transform="rotate(-7 106 65)">
      <path
        d="M82 14H121L145 38V102Q145 112 135 112H82Q72 112 72 102V24Q72 14 82 14Z"
        fill="url(#sheet-face)"
        stroke="currentColor"
        stroke-opacity=".6"
        stroke-width="1.6"
      />
      <path
        d="M121 14V31Q121 38 128 38H145"
        fill="var(--soft)"
        stroke="currentColor"
        stroke-opacity=".6"
        stroke-width="1.6"
      />
      <g stroke="currentColor" stroke-linecap="round" stroke-width="4">
        <path d="M87 37H104" opacity=".76" />
        <path d="M87 54H127 M87 66H117 M87 78H110" opacity=".25" />
      </g>
    </g>
    <rect
      x="116"
      y="76"
      width="50"
      height="38"
      rx="10"
      fill="url(#sheet-tag)"
      stroke="var(--paper)"
      stroke-width="3"
    />
    <path
      d="M132 89L126 95L132 101M150 89L156 95L150 101M143 87L139 103"
      stroke="white"
      stroke-width="2.4"
      stroke-linecap="round"
      stroke-linejoin="round"
    />
    <path
      d="M169 13Q170 22 178 23Q170 24 169 33Q168 24 160 23Q168 22 169 13Z"
      fill="currentColor"
      opacity=".78"
    />
    <path
      d="M53 100v10M48 105h10"
      stroke="currentColor"
      stroke-width="2"
      stroke-linecap="round"
      opacity=".6"
    />
  </svg>
</template>
