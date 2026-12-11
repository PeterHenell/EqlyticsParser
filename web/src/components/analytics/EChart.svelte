<script lang="ts" module>
  import * as echarts from 'echarts/core'
  import { BarChart, LineChart, ScatterChart } from 'echarts/charts'
  import { DataZoomComponent, GridComponent, LegendComponent, TooltipComponent, MarkLineComponent } from 'echarts/components'
  import { CanvasRenderer } from 'echarts/renderers'

  echarts.use([LineChart, BarChart, ScatterChart, GridComponent, TooltipComponent, LegendComponent, DataZoomComponent, MarkLineComponent, CanvasRenderer])

  export type Option = echarts.EChartsCoreOption

  /** Shared dark styling: recessive axes and grid, readable text. */
  export const axis = {
    axisLine: { lineStyle: { color: '#3f3f46' } },
    axisTick: { show: false },
    axisLabel: { color: '#a1a1aa', fontSize: 11 },
    splitLine: { lineStyle: { color: '#27272a' } },
  }
  export const tooltip = {
    backgroundColor: 'rgba(24,24,27,0.96)',
    borderColor: '#3f3f46',
    textStyle: { color: '#e4e4e7', fontSize: 12 },
  }
</script>

<script lang="ts">
  let {
    option,
    height = 260,
    onclick,
  }: { option: Option; height?: number; onclick?: (p: { dataIndex: number; seriesIndex: number; data: unknown }) => void } = $props()

  let el: HTMLDivElement
  let chart: echarts.ECharts | null = null

  $effect(() => {
    chart = echarts.init(el, null, { renderer: 'canvas' })
    chart.on('click', (p) => onclick?.(p as never))
    const ro = new ResizeObserver(() => chart?.resize())
    ro.observe(el)
    return () => {
      ro.disconnect()
      chart?.dispose()
      chart = null
    }
  })

  $effect(() => {
    chart?.setOption({ backgroundColor: 'transparent', textStyle: { fontFamily: 'inherit' }, ...option }, true)
  })
</script>

<div bind:this={el} style:height="{height}px" class="w-full"></div>
