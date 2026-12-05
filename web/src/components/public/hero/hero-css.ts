import styles from "./hero.module.css";

const classes = new Map(Object.entries(styles));

/** A class of hero.module.css by name; empty when there is none (tsc has no idea which exist). */
export function css(name: string): string {
  return classes.get(name) ?? "";
}
