/** @type {import('next').NextConfig} */
const nextConfig = {
  // 产物自带 server.js，部署时不必带 node_modules
  output: 'standalone',
};

export default nextConfig;