"use client"
import NextLink from "next/link"
import MuiLink, { type LinkProps as MuiLinkProps } from "@mui/material/Link"
import type { ComponentProps } from "react"
type NextProps = ComponentProps<typeof NextLink>
type Props = Omit<NextProps, "className"> & { sx?: Record<string, any> } & Omit<MuiLinkProps, "href" | "className" | "sx" | "component">
export default function Link({ sx, ...props }: Props) { return <MuiLink component={NextLink} sx={{ textDecoration: "none", ...sx }} {...props} /> }
