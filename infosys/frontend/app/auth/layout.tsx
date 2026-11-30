import Box from "@mui/material/Box"
export default function AuthLayout({
  children,
}: {
  children: React.ReactNode
}) {
  return <Box component="div" sx={{"minHeight":"100vh"}}>{children}</Box>
}
