const config = {
  projectName: 'taro-demo',
  date: '2026-12-18',
  designWidth: 750,
  deviceRatio: { 640: 2.34 / 2, 750: 1, 375: 2 },
  sourceRoot: 'src',
  outputRoot: 'dist',
  framework: 'react',
  compiler: { type: 'webpack5', prebundle: { enable: false } },
  mini: {},
  h5: {},
};

module.exports = function (merge) {
  return merge({}, config, process.env.NODE_ENV === 'development' ? require('./dev') : require('./prod'));
};