const path = require('node:path');
const webpack = require('webpack');
const HtmlWebpackPlugin = require('html-webpack-plugin');
const CopyPlugin = require('copy-webpack-plugin');

module.exports = (_env, argv) => {
  const isProduction = argv.mode === 'production';
  const backendUrl = process.env.BACKEND_URL ?? 'http://localhost:8080';
  const chatwootBaseUrl = process.env.CHATWOOT_BASE_URL ?? 'https://app.chatwoot.com';
  const chatwootWebsiteToken = process.env.CHATWOOT_WEBSITE_TOKEN ?? 'TSZHw92QX8r6RKPMc6739EXf';
  const sentryDsn =
    process.env.SENTRY_DSN ??
    'https://4bf4758d59976bb74d609a8493fd6136@o4505965467533312.ingest.us.sentry.io/4511727591292929';
  const appVersion = require('../package.json').version;

  return {
    mode: isProduction ? 'production' : 'development',
    entry: path.resolve(__dirname, 'src', 'index.tsx'),
    output: {
      path: path.resolve(__dirname, 'dist'),
      filename: isProduction ? 'assets/[name].[contenthash].js' : 'assets/[name].js',
      publicPath: '/',
      clean: true,
    },
    resolve: {
      extensions: ['.tsx', '.ts', '.jsx', '.js'],
      alias: {
        '@nasnet/ui': path.resolve(__dirname, 'src', 'ui'),
        '@nasnet/mocks': path.resolve(__dirname, 'src', 'mocks'),
      },
    },
    module: {
      rules: [
        {
          test: /\.(ts|tsx|js|jsx)$/,
          exclude: /node_modules/,
          use: {
            loader: 'babel-loader',
            options: {
              cacheDirectory: true,
            },
          },
        },
        {
          test: /\.module\.scss$/,
          use: [
            'style-loader',
            {
              loader: 'css-loader',
              options: {
                esModule: false,
                modules: {
                  namedExport: false,
                  exportLocalsConvention: 'as-is',
                  localIdentName: isProduction
                    ? '[hash:base64:6]'
                    : '[name]__[local]__[hash:base64:4]',
                },
                importLoaders: 1,
              },
            },
            'sass-loader',
          ],
        },
        {
          test: /\.scss$/,
          exclude: /\.module\.scss$/,
          use: ['style-loader', 'css-loader', 'sass-loader'],
        },
        {
          test: /\.css$/,
          use: [
            'style-loader',
            { loader: 'css-loader', options: { importLoaders: 1 } },
            'postcss-loader',
          ],
        },
        {
          test: /\.(woff2?|ttf|eot)$/,
          type: 'asset/resource',
          generator: { filename: 'assets/fonts/[name].[contenthash][ext]' },
        },
      ],
    },
    plugins: [
      new webpack.DefinePlugin({
        __BACKEND_URL__: JSON.stringify(backendUrl),
        __CHATWOOT_BASE_URL__: JSON.stringify(chatwootBaseUrl),
        __CHATWOOT_WEBSITE_TOKEN__: JSON.stringify(chatwootWebsiteToken),
        __SENTRY_DSN__: JSON.stringify(sentryDsn),
        __APP_VERSION__: JSON.stringify(appVersion),
      }),
      new HtmlWebpackPlugin({
        template: path.resolve(__dirname, 'public', 'index.html'),
        title: 'Nasnet Panel',
      }),
      new CopyPlugin({
        patterns: [
          {
            from: path.resolve(__dirname, 'public'),
            to: path.resolve(__dirname, 'dist'),
            globOptions: { ignore: ['**/index.html'] },
          },
        ],
      }),
    ],
    devtool: isProduction ? 'source-map' : 'eval-cheap-module-source-map',
    performance: { hints: false },
    devServer: {
      historyApiFallback: true,
      port: Number(process.env.PORT || 3000),
      host: '0.0.0.0',
      hot: true,
      client: { overlay: { errors: true, warnings: false } },
      static: [
        {
          directory: path.resolve(__dirname, 'public'),
          publicPath: '/',
        },
      ],
    },
  };
};
