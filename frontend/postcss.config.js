// postcss-loader passes webpack's mode, so production builds get minified CSS.
module.exports = (api) => ({
  plugins: {
    '@tailwindcss/postcss': { optimize: api.mode === 'production' },
  },
});
