/**
 * How the workflow screens keep up with the server: they ask again every 5 s
 * while the tab is visible (SWR skips the interval while it is hidden). SWR
 * waits for an answer before it counts the 5 s again, so a run that ends just
 * after the server read it shows within 5 s plus the time of two requests.
 */
export const polling = { refreshInterval: 5000 }
