import type { LocationQueryValue } from 'vue-router'

export function queryText(value: LocationQueryValue | LocationQueryValue[] | undefined) {
  return typeof value === 'string' ? value : ''
}
