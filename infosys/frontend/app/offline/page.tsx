import Box from "@mui/material/Box"
export default function OfflinePage() {
  return (
    <Box component="main" sx={{"display":"flex","minHeight":"100vh","flexDirection":"column","alignItems":"center","justifyContent":"center","gap":"16px","p":"32px"}}>
      <Box component="h1" sx={{"fontSize":24,"fontWeight":600}}>You are offline</Box>
      <Box component="p" sx={{"color":"var(--mui-palette-text-secondary)"}}>
        Verdant could not reach the network. Cached pages remain available, and
        your data will sync automatically once the connection returns.
      </Box>
      <Box component="a" href="/dashboard" sx={{"fontSize":14,"color":"var(--mui-palette-primary-main)","textDecoration":"underline"}}>
        Try again
      </Box>
    </Box>
  )
}
