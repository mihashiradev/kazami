// Plural forms. The order of variants in a dictionary follows the language: 'one | few | many' or 'one | many'.
const two = (n) => (n === 1 ? 0 : 1)
/** "1 хост, 2 хоста, 5 хостов, 21 хост" */
function east(n) {
  const a = n % 100
  const b = n % 10
  if (a > 10 && a < 20) return 2
  return b === 1 ? 0 : b > 1 && b < 5 ? 1 : 2
}
/** 1 host, 2 hosty, 5 hostów, 21 hostów, 22 hosty */
const polish = (n) => (n === 1 ? 0 : n % 10 > 1 && n % 10 < 5 && !(n % 100 > 10 && n % 100 < 20) ? 1 : 2)
/** 1 server, 2 servery, 5 serverů, 22 serverů */
const west = (n) => (n === 1 ? 0 : n > 1 && n < 5 ? 1 : 2)
/** 1 server, 2 servere, 20 de servere, 101 servere */
const romanian = (n) => (n === 1 ? 0 : n === 0 || (n % 100 > 0 && n % 100 < 20) ? 1 : 2)

const RULES = {
  ru: [3, east], uk: [3, east], pl: [3, polish], cs: [3, west], sk: [3, west], ro: [3, romanian],
  fr: [2, (n) => (n < 2 ? 0 : 1)], // 0 serveur
}
/** How many variants a number has in this language */
export const pluralForms = (lang) => RULES[lang]?.[0] ?? 2
const ruleOf = ([forms, pick]) => (choice, length) => Math.min(length - 1, (length < forms ? two : pick)(Math.abs(choice)))
export const pluralRules = Object.fromEntries(Object.entries(RULES).map(([lang, rule]) => [lang, ruleOf(rule)]))
