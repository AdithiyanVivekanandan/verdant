/** @type {import('next').NextConfig} */
const apiTarget = process.env.VERDANT_API_URL || process.env.NEXT_PUBLIC_API_URL || "http://127.0.0.1:8004"

const nextConfig = {
  reactStrictMode: true,
  poweredByHeader: false,
  compress: true,
  images: {
    formats: ["image/avif", "image/webp"],
  },
  async rewrites() {
    return [
      {
        source: "/api/v1/:path*",
        destination: `${apiTarget.replace(/\/$/, "")}/api/v1/:path*`,
      },
    ]
  },
}

module.exports = nextConfig
