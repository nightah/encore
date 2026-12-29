/** How wide a page's content may grow: pages of tables and cards use large screens, pages of forms and prose stay at a readable width. */
export const PAGE_WIDTH = {
  text: "max-w-[1200px]",
  wide: "max-w-[1200px] min-[1800px]:max-w-[1600px] min-[2400px]:max-w-[2160px] min-[3200px]:max-w-[2880px]",
} as const;
