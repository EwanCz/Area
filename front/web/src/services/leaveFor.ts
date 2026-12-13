/** Sends the browser to another site. Apart, since jsdom cannot navigate. */
export const leaveFor = (url: string) => window.location.assign(url)
