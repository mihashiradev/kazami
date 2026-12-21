/** Whether it looks like an IPv4/IPv6 address or a subnet; the hub does the exact check */
export const isNetwork = (s) => /^(\d{1,3}\.){3}\d{1,3}(\/\d{1,2})?$|^[0-9a-f:]+(\/\d{1,3})?$/i.test(s)
