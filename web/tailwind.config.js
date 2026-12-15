module.exports = {
  content: [
    './src/components/**/*.{js,ts,jsx,tsx}',
    './src/features/**/*.{js,ts,jsx,tsx}',
    './src/pages/**/*.{js,ts,jsx,tsx}',
    './src/lib/**/*.{js,ts,jsx,tsx}',
    './src/types/**/*.{js,ts,jsx,tsx}',
  ],
  darkMode: 'media', // or 'media' or 'class'
  theme: {
    container: {
      center: true,
      padding: {
        DEFAULT: '1rem',
        sm: '2rem',
      },
    },

    fontFamily: {
      sans: ['var(--font-inter)', 'Inter', 'system-ui', 'sans-serif'],
      display: ['var(--font-inter)', 'Inter', 'system-ui', 'sans-serif'],
      name: ['var(--font-inter)', 'Inter', 'system-ui', 'sans-serif'],
      mono: ['var(--font-inter)', 'Inter', 'system-ui', 'sans-serif'],
    },

    extend: {
      colors: {
        ink: '#000000',
        'ink-soft': '#3D4A47',
        'ink-mute': '#30443F',
        'ink-faint': '#869590',
        surface: '#F3FAF8',
        'surface-deep': '#E0F2ED',
        line: '#C9DED8',
        danger: '#B42318',
        'mint-ink': '#086754',
        brand: {
          green: '#17A589',
          'light-green': '#D1F2EB',
          'dark-green': '#086754',
          navy: '#000000',
          cobalt: '#086754',
          mint: '#17A589',
        },
        pastel: {
          sky: { DEFAULT: '#D1F2EB', deep: '#A3E4D7' },
          sand: { DEFAULT: '#E3F8F3', deep: '#D1F2EB' },
          sage: { DEFAULT: '#D1F2EB', deep: '#A3E4D7' },
          lavender: { DEFAULT: '#D6F1EA', deep: '#B6E4D9' },
          rose: { DEFAULT: '#EAF8F5', deep: '#D6F1EA' },
        },
      },

      borderRadius: {
        field: '12px',
        card: '14px',
        btn: '14px',
        panel: '16px',
      },

      boxShadow: {
        btn: '2px 2px 0 rgb(8 103 84 / 0.4)',
        'btn-hover': '4px 4px 0 rgb(8 103 84 / 0.4)',
        'card-hover': '0 12px 26px -10px rgb(0 0 0 / 0.22)',
        dropdown: '0 16px 36px -12px rgb(0 0 0 / 0.25)',
        'focus-field': '0 0 0 3px rgb(8 103 84 / 0.13)',
        'focus-ring': '0 0 0 3px #fff, 0 0 0 5.5px #086754',
      },

      backgroundImage: {
        'pastel-sky-grad': 'linear-gradient(180deg,#D1F2EB 0%,#A3E4D7 100%)',
        'pastel-sand-grad': 'linear-gradient(180deg,#E3F8F3 0%,#D1F2EB 100%)',
        'pastel-sage-grad': 'linear-gradient(180deg,#D1F2EB 0%,#A3E4D7 100%)',
        'pastel-lavender-grad': 'linear-gradient(180deg,#D6F1EA 0%,#B6E4D9 100%)',
        'pastel-rose-grad': 'linear-gradient(180deg,#EAF8F5 0%,#D6F1EA 100%)',
        'pastel-neutral-grad': 'linear-gradient(180deg,#F3FAF8 0%,#E0F2ED 100%)',
        shimmer: 'linear-gradient(90deg,#F3FAF8 25%,#E0F2ED 50%,#F3FAF8 75%)',
      },

      transitionDuration: {
        120: '120ms',
        180: '180ms',
        240: '240ms',
      },
      transitionTimingFunction: {
        pop: 'cubic-bezier(.34,1.56,.64,1)',
      },
      keyframes: {
        'rise-in': {
          from: { opacity: '0', transform: 'translateY(8px)' },
          to: { opacity: '1', transform: 'translateY(0)' },
        },
        shimmer: {
          from: { backgroundPosition: '200% 0' },
          to: { backgroundPosition: '-200% 0' },
        },
        shake: {
          '0%, 100%': { transform: 'translateX(0)' },
          '20%, 60%': { transform: 'translateX(-3px)' },
          '40%, 80%': { transform: 'translateX(3px)' },
        },
        'toast-in': {
          from: { opacity: '0', transform: 'translateY(16px)' },
          to: { opacity: '1', transform: 'translateY(0)' },
        },
        'dropdown-in': {
          from: { opacity: '0', transform: 'translateY(-6px)' },
          to: { opacity: '1', transform: 'translateY(0)' },
        },
      },
      animation: {
        'rise-in': 'rise-in 240ms ease-out both',
        shimmer: 'shimmer 1.4s linear infinite',
        shake: 'shake 200ms ease-in-out',
        'toast-in': 'toast-in 240ms ease-out both',
        'dropdown-in': 'dropdown-in 140ms ease-out both',
      },
    },
  },
  variants: {
    extend: {},
  },
  plugins: [
    require('@tailwindcss/forms'),
    require('@tailwindcss/typography'),
    require('@tailwindcss/aspect-ratio'),
  ],
}
