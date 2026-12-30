<script setup lang="ts">
import { computed, ref } from 'vue'
import { ElDialog, ElSelect, ElOption } from 'element-plus'
import 'element-plus/es/components/select/style/css'
import { Settings2, Plus, Check, KeyRound, RefreshCw, Trash2 } from '@lucide/vue'
import { apiUrl } from '../../api/config'

type Usage = { Calls: number; Tokens: number; Missing: number }
type Profile = { ID:string; Version:string; Name:string; Model:string; URL:string; Active:boolean; Tested:boolean; Changed:boolean; Today:Usage; Total:Usage }
type Checks = { Stream:boolean; JSON:boolean; Millis:number }
const emit = defineEmits<{ activated: [] }>()
const open = ref(false)
const busy = ref('')
const error = ref('')
const notice = ref('')
const items = ref<Profile[]>([])
const models = ref<string[]>([])
const checks = ref<Checks>()
const blank = () => ({ID:'',Version:'',Name:'',Model:'',URL:'',Key:''})
const draft = ref(blank())
const selected = computed(() => items.value.find(p => p.ID === draft.value.ID))
const dirty = computed(() => {
  const p=selected.value, d=draft.value
  return !!d.Key || d.Name!==(p?.Name??'') || d.URL!==(p?.URL??'') || d.Model!==(p?.Model??'')
})
const needsKey = computed(() => !selected.value || selected.value.URL!==draft.value.URL)
const canSave = computed(() => draft.value.Name && draft.value.Model && draft.value.URL && (!needsKey.value || draft.value.Key))
const tested = computed(() => !dirty.value && selected.value?.Tested)
const usage = computed(() => [{label:'今日',data:selected.value?.Today},{label:'累计',data:selected.value?.Total}])
function clearStatus(){error.value='';notice.value='';checks.value=undefined}
function select(p?:Profile){
  if (dirty.value && !window.confirm('放弃尚未保存的修改？')) return
  draft.value=p?{ID:p.ID,Version:p.Version,Name:p.Name,URL:p.URL,Model:p.Model,Key:''}:blank()
  models.value=[];clearStatus()
}
function close(done:()=>void){
  if (!busy.value && (!dirty.value || window.confirm('放弃尚未保存的修改？'))) {
    draft.value=blank(); models.value=[]; clearStatus(); done()
  }
}
async function api<T>(action:string,body:object={}):Promise<T>{
  const r=await fetch(apiUrl('/model-config/'+action),{method:'POST',headers:{'Content-Type':'application/json','X-FantasyHub':'models'},body:JSON.stringify(body)})
  const data=await r.json().catch(()=>null)
  if(!r.ok || !data) throw new Error(data?.error || '无法访问模型配置，请检查后端服务。')
  return data.data
}
async function refresh(id?:string){
  items.value=await api<Profile[]>('list')
  const p=id?items.value.find(x=>x.ID===id):items.value.find(x=>x.Active)??items.value[0]
  draft.value=blank();select(p)
}
async function run(action:string){
  if(busy.value)return
  if(action==='delete'&&!window.confirm('删除此配置、钥匙串密钥和用量记录？'))return
  if(action==='activate'&&!window.confirm('切换全局模型？生成复习知识点等后台任务会使用此模型，任务资料可能发送至 '+draft.value.URL+'，并产生费用。'))return
  busy.value=action; clearStatus()
  try{
    if(action==='list'){await refresh();return}
    if(action==='models'){
      models.value=[]
      models.value=await api<string[]>('models',draft.value)
      notice.value=models.value.length?'已获取 '+models.value.length+' 个模型，可搜索或输入 ID。':'列表为空，请手动输入模型 ID。'
      return
    }
    if(action==='delete'){await api('delete',draft.value);await refresh();notice.value='配置已删除';return}
    let id=draft.value.ID
    if(dirty.value){
      id=await api<string>('save',draft.value)
      draft.value.Key=''
      await refresh(id)
    }
    if(action==='test'){
      const result=await api<Checks>('test',draft.value)
      await refresh(id);checks.value=result
      if(!result.Stream||!result.JSON)error.value='测试未通过，请检查地址、密钥和模型能力。当前模型保持不变。'
    }else if(action==='activate'){
      await api('activate',draft.value);emit('activated');await refresh(id);notice.value='已全局启用，新请求立即使用此模型。'
    }else notice.value='已保存。通过测试后可手动启用。'
  }catch(e){error.value=e instanceof Error?e.message:'操作失败，请稍后重试'}
  finally{busy.value=''}
}
function show(){open.value=true;items.value=[];void run('list')}
</script>

<template>
  <button type="button" class="rv-button" @click="show"><Settings2 :size="16" aria-hidden="true"/> 模型配置</button>
  <ElDialog v-model="open" title="模型配置" width="min(780px, 94vw)" class="fh-model-dialog" append-to-body destroy-on-close align-center :before-close="close" :close-on-click-modal="false">
    <div class="model-layout" :aria-busy="!!busy">
      <aside>
        <strong>我的配置</strong>
        <button v-for="p in items" :key="p.ID" class="entry" :class="{picked:p.ID===draft.ID}" :disabled="!!busy" @click="select(p)">
          <span>{{p.Name}}</span><small v-if="p.Active"><Check :size="13"/> {{p.Changed?'旧版生效中':'当前使用'}}</small><small v-else>{{p.Tested?'已通过测试':'待测试'}}</small>
        </button>
        <button class="add" :disabled="!!busy" @click="select()"><Plus :size="15"/> 新增配置</button>
      </aside>
      <section>
        <div class="heading"><strong>{{selected?'编辑配置':'新增配置'}}</strong><span>全局 · OpenAI 兼容接口</span></div>
        <fieldset :disabled="!!busy">
          <label>配置名称<input v-model.trim="draft.Name" placeholder="例如：主力模型" maxlength="50" @input="clearStatus"/></label>
          <label>API 地址<input v-model.trim="draft.URL" type="url" placeholder="https://example.com/v1" spellcheck="false" @input="draft.Key='';models=[];clearStatus()"/></label>
          <label>API Key<input v-model.trim="draft.Key" type="password" autocomplete="new-password" :placeholder="needsKey?'请输入密钥':'已存入钥匙串，留空保持不变'" @input="models=[];clearStatus()"/></label>
          <div class="hint"><KeyRound :size="13"/> 密钥保存在 macOS 钥匙串，更换地址需重新输入。</div>
          <div class="model-picker"><label for="fh-model-id">模型名称</label>
            <div class="pick-row">
              <ElSelect id="fh-model-id" v-model="draft.Model" :disabled="!!busy" filterable allow-create default-first-option clearable placeholder="搜索或输入模型 ID 后选择" @change="clearStatus">
                <ElOption v-for="m in models" :key="m" :value="m" :label="m"/>
              </ElSelect>
              <button :disabled="!draft.URL || (needsKey&&!draft.Key)" @click="run('models')"><RefreshCw :size="14"/>{{busy==='models'?'获取中…':'获取模型'}}</button>
            </div>
          </div>
        </fieldset>
        <div class="results" role="status">
          <span v-if="busy==='test'">正在测试流式问答与 JSON 输出…</span>
          <span v-else-if="checks">流式问答 {{checks.Stream?'✓':'失败'}} · JSON 输出 {{checks.JSON?'✓':'失败'}} · {{(checks.Millis/1000).toFixed(1)}} 秒</span>
          <span v-else-if="notice">{{notice}}</span>
          <span v-else-if="tested">✓ 已通过流式问答和 JSON 测试</span>
          <span v-else>测试会发起两次短请求，计入用量，可能产生费用。</span>
          <p v-if="error" role="alert">{{error}}</p>
        </div>
        <div v-if="selected" class="usage">
          <div><b>用量统计</b><span>调用次数</span><span>Token 用量</span></div>
          <div v-for="row in usage" :key="row.label"><span>{{row.label}}</span><span>{{row.data?.Calls.toLocaleString()}}</span><span>{{row.data && row.data.Missing && row.data.Missing === row.data.Calls ? "—" : row.data?.Tokens.toLocaleString()}}<small v-if="row.data?.Missing">（{{row.data.Missing}} 次未知）</small></span></div>
        </div>
        <footer>
          <button v-if="selected" class="remove" :title="selected.Active?'请先启用其他配置':'删除配置'" :disabled="!!busy||selected.Active" @click="run('delete')"><Trash2 :size="14"/>删除</button>
          <button :disabled="!!busy||!canSave" @click="run('test')">{{dirty?'保存并测试':'测试连接'}}</button>
          <button :disabled="!!busy||!canSave||!dirty" @click="run('save')">保存</button>
          <button class="primary" :disabled="!!busy||!tested||(selected?.Active&&!selected.Changed)" @click="run('activate')">{{selected?.Active&&!selected.Changed&&!dirty?'当前使用':'设为当前'}}</button>
        </footer>
      </section>
    </div>
  </ElDialog>
</template>

<style scoped>
:global(.el-dialog.fh-model-dialog){background:var(--color-paper);border-radius:18px;padding:22px;max-height:92dvh;overflow:auto}
.model-layout{display:grid;grid-template-columns:190px minmax(0,1fr);gap:22px;color:var(--color-ink);font-size:14px}
aside{border-right:1px solid var(--color-line);padding-right:14px;min-width:0}
aside strong{display:block;margin-bottom:12px}
button,.hint,.entry small{display:flex;align-items:center;gap:5px}
button{border:1px solid var(--color-line-strong);padding:8px 12px;border-radius:9px;background:var(--color-paper);color:var(--color-ink);white-space:nowrap;font-size:13px;cursor:pointer}
button:hover:not(:disabled){background:var(--color-wash)}
button:disabled{opacity:.48;cursor:default}
.entry,.add{width:100%;margin-bottom:7px}
.entry{align-items:flex-start;flex-direction:column;border-color:transparent;background:transparent}
.entry span{overflow:hidden;text-overflow:ellipsis;max-width:100%}
.entry.picked{background:var(--color-wash);border-color:var(--color-line)}
.entry small,.results{color:var(--color-success)}
.add{justify-content:center;border-style:dashed}
section,fieldset{min-width:0}
.heading,.pick-row,footer{display:flex;align-items:center;gap:8px}
.heading{justify-content:space-between;flex-wrap:wrap}
.heading span,.hint{color:var(--color-muted);font-size:12px}
fieldset{margin:0;border:0;padding:0}
label{display:block;font-weight:500;margin:12px 0 5px}
input{display:block;width:100%;box-sizing:border-box;background:var(--color-paper);color:var(--color-ink);border:1px solid var(--color-line-strong);border-radius:8px;height:37px;margin-top:5px;padding:0 11px;font-size:14px}
.pick-row :deep(.el-select__wrapper){min-height:37px;border-radius:8px;box-shadow:0 0 0 1px var(--color-line-strong) inset}
.results{margin:12px 0;font-size:13px;line-height:1.6}
.results p,.remove{color:var(--color-danger)}
.usage{border-radius:10px;background:var(--color-wash);padding:10px 14px;font-variant-numeric:tabular-nums;font-size:13px}
.usage div{display:grid;grid-template-columns:1fr 1fr 1.6fr;text-align:right;line-height:1.8}
.usage div :first-child{text-align:left}
footer{justify-content:flex-end;flex-wrap:wrap;margin-top:16px}
.remove{margin-right:auto;border:0}
.primary,.primary:hover:not(:disabled){background:var(--color-ink);color:var(--color-paper)}
@media(max-width:680px){.model-layout{grid-template-columns:1fr;gap:12px}aside{display:flex;overflow:auto;border:0;gap:6px;padding:0}aside strong{display:none}.entry,.add{width:auto;flex:none}.entry span{max-width:130px}button{padding:7px 9px}}
</style>
