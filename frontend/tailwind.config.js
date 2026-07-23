/** @type {import('tailwindcss').Config} */
export default {
  darkMode: 'class',
  content: [
    "./index.html",
    "./src/**/*.{js,ts,jsx,tsx}",
  ],
  theme: {
    extend: {
      colors: {
        brand: {
          50:  '#f0f5ff',
          100: '#e0eaff',
          200: '#c2d5ff',
          300: '#93b4ff',
          400: '#6e8fff',
          500: '#4f6bff',
          600: '#3a45e8',
          700: '#2e34c7',
          800: '#272da0',
          900: '#242a7e',
          950: '#181b4e',
        },
        surface: {
          50:  '#fafbfc',
          100: '#f4f6f8',
          200: '#e9ecf1',
          300: '#d5dbe3',
          400: '#aeb7c5',
          500: '#8693a4',
          600: '#6c788c',
          700: '#545f70',
          800: '#3e4654',
          900: '#2a303a',
          950: '#16191f',
        },
        accent: {
          50:  '#f0fdf6',
          100: '#d9f9e9',
          200: '#b4f2d0',
          300: '#7ce6ac',
          400: '#3fd282',
          500: '#1ab565',
          600: '#0e9550',
          700: '#0e7642',
          800: '#105e37',
          900: '#0f4d2f',
        },
        danger: {
          50:  '#fef2f2',
          100: '#fee2e2',
          200: '#fecaca',
          500: '#ef4444',
          600: '#dc2626',
          700: '#b91c1c',
          900: '#7f1d1d',
        },
        warning: {
          50:  '#fffbeb',
          100: '#fef3c7',
          500: '#f59e0b',
          600: '#d97706',
          900: '#78350f',
        },
        info: {
          50:  '#eff6ff',
          100: '#dbeafe',
          500: '#3b82f6',
          600: '#2563eb',
          900: '#1e3a8a',
        },
      },
      fontFamily: {
        sans: ['"Inter"', '"PingFang SC"', '"Microsoft YaHei"', 'system-ui', 'sans-serif'],
        mono: ['"JetBrains Mono"', '"Fira Code"', '"Cascadia Code"', 'monospace'],
      },
      fontSize: {
        '2xs': ['0.6875rem', { lineHeight: '1rem' }],
      },
      boxShadow: {
        'xs':         '0 1px 2px 0 rgb(0 0 0 / 0.04)',
        'card':       '0 1px 3px 0 rgb(0 0 0 / 0.04), 0 1px 2px -1px rgb(0 0 0 / 0.06)',
        'card-hover': '0 4px 12px -2px rgb(0 0 0 / 0.08), 0 2px 6px -1px rgb(0 0 0 / 0.04)',
        'card-dark':  '0 1px 3px 0 rgb(0 0 0 / 0.3)',
        'modal':      '0 20px 60px -12px rgb(0 0 0 / 0.18)',
        'glow-brand': '0 0 0 1px rgb(58 69 232 / 0.15), 0 4px 20px -2px rgb(58 69 232 / 0.25)',
        'glow-accent':'0 0 0 1px rgb(26 181 101 / 0.15), 0 4px 20px -2px rgb(26 181 101 / 0.25)',
      },
      borderRadius: {
        '4xl': '2rem',
      },
      animation: {
        'fade-in':       'fadeIn 0.3s ease-out',
        'fade-in-up':    'fadeInUp 0.4s ease-out',
        'slide-in-left': 'slideInLeft 0.3s ease-out',
        'scale-in':      'scaleIn 0.2s ease-out',
        'shimmer':       'shimmer 1.8s linear infinite',
        'spin-slow':     'spin 2.5s linear infinite',
        'pulse-soft':    'pulseSoft 2s ease-in-out infinite',
        'theme-in':      'themeIn 0.4s ease-out',
        'glow-pulse':    'glowPulse 3s ease-in-out infinite',
        'scan-down':     'scanDown 4s linear infinite',
        'float':         'float 6s ease-in-out infinite',
      },
      keyframes: {
        fadeIn: {
          '0%':   { opacity: '0' },
          '100%': { opacity: '1' },
        },
        fadeInUp: {
          '0%':   { opacity: '0', transform: 'translateY(12px)' },
          '100%': { opacity: '1', transform: 'translateY(0)' },
        },
        slideInLeft: {
          '0%':   { opacity: '0', transform: 'translateX(-8px)' },
          '100%': { opacity: '1', transform: 'translateX(0)' },
        },
        scaleIn: {
          '0%':   { opacity: '0', transform: 'scale(0.95)' },
          '100%': { opacity: '1', transform: 'scale(1)' },
        },
        shimmer: {
          '0%':   { backgroundPosition: '-200% 0' },
          '100%': { backgroundPosition: '200% 0' },
        },
        pulseSoft: {
          '0%, 100%': { opacity: '1' },
          '50%':      { opacity: '0.5' },
        },
        themeIn: {
          '0%':   { opacity: '0', transform: 'rotate(-90deg) scale(0.5)' },
          '100%': { opacity: '1', transform: 'rotate(0deg) scale(1)' },
        },
        glowPulse: {
          '0%, 100%': { boxShadow: '0 0 20px -5px rgb(58 69 232 / 0.2), 0 0 0 1px rgb(58 69 232 / 0.15)' },
          '50%':      { boxShadow: '0 0 35px -5px rgb(58 69 232 / 0.4), 0 0 0 1px rgb(58 69 232 / 0.3)' },
        },
        scanDown: {
          '0%':   { transform: 'translateY(-100%)' },
          '100%': { transform: 'translateY(400%)' },
        },
        float: {
          '0%, 100%': { transform: 'translateY(0px)' },
          '50%':      { transform: 'translateY(-10px)' },
        },
      },
      transitionTimingFunction: {
        'spring': 'cubic-bezier(0.34, 1.56, 0.64, 1)',
      },
      backgroundImage: {
        'gradient-radial': 'radial-gradient(var(--tw-gradient-stops))',
        'grid-light': 'linear-gradient(to right, rgb(0 0 0 / 0.03) 1px, transparent 1px), linear-gradient(to bottom, rgb(0 0 0 / 0.03) 1px, transparent 1px)',
        'grid-dark':  'linear-gradient(to right, rgb(255 255 255 / 0.03) 1px, transparent 1px), linear-gradient(to bottom, rgb(255 255 255 / 0.03) 1px, transparent 1px)',
      },
    },
  },
  plugins: [],
}
