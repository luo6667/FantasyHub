import { defineAsyncComponent } from 'vue'
import ChartLoading from './ChartLoading.vue'

export const AsyncChart = defineAsyncComponent({
  loader: () => import('./WorkbenchChart.vue'),
  loadingComponent: ChartLoading,
})
