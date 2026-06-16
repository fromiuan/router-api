<script setup>
import { computed, onMounted, reactive, ref } from 'vue'

const filters = reactive({
  service_name: '',
  route_like: '',
  keyword: '',
  route_method: '',
  route_type: '',
  page: 1,
  page_size: 20
})

const routes = ref([])
const serviceNames = ref([])
const total = ref(0)
const loading = ref(false)
const tasks = ref([])
const taskTotal = ref(0)
const taskLoading = ref(false)
const taskDialogOpen = ref(false)
const saving = ref(false)
const error = ref('')
const message = ref('')
const toast = reactive({
  visible: false,
  type: 'success',
  text: ''
})
let toastTimer = 0
const editing = ref(null)
const editingMode = ref('edit')
const selectedRoute = ref(null)
const form = reactive({})
const jsonText = reactive({
  extra: '{}'
})
const jsonErrors = reactive({
  extra: ''
})
const schemaEditors = reactive({
  route_request: [],
  route_response: []
})
const schemaTypes = ['object', 'array', 'string', 'integer', 'number', 'boolean']
const jsonImport = reactive({
  visible: false,
  field: '',
  title: '',
  text: '',
  error: ''
})
let schemaNodeID = 0

const totalPages = computed(() => Math.max(1, Math.ceil(total.value / filters.page_size)))
const canPrev = computed(() => filters.page > 1)
const canNext = computed(() => filters.page < totalPages.value)

function showToast(type, text) {
  window.clearTimeout(toastTimer)
  toast.type = type
  toast.text = text
  toast.visible = true
  toastTimer = window.setTimeout(() => {
    toast.visible = false
  }, 2000)
}

function buildQuery() {
  const params = new URLSearchParams()
  Object.entries(filters).forEach(([key, value]) => {
    if (value !== '' && value !== null && value !== undefined) {
      params.set(key, value)
    }
  })
  return params.toString()
}

async function request(url, options = {}) {
  const response = await fetch(url, {
    headers: { 'Content-Type': 'application/json' },
    ...options
  })
  const data = await response.json().catch(() => ({}))
  if (!response.ok) {
    throw new Error(data.error || `请求失败: ${response.status}`)
  }
  return data
}

async function loadRoutes(page = filters.page) {
  loading.value = true
  error.value = ''
  message.value = ''
  filters.page = page
  try {
    const data = await request(`/api/v1/routes?${buildQuery()}`)
    routes.value = data.list || []
    total.value = data.total || 0
    if (filters.page > totalPages.value) {
      await loadRoutes(totalPages.value)
    }
  } catch (err) {
    error.value = err.message
  } finally {
    loading.value = false
  }
}

async function loadServiceNames() {
  try {
    const data = await request('/api/v1/services')
    serviceNames.value = data.list || []
  } catch (err) {
    showToast('error', err.message)
  }
}

async function loadTasks() {
  taskLoading.value = true
  try {
    const data = await request('/api/v1/scan-tasks?page=1&page_size=8')
    tasks.value = data.list || []
    taskTotal.value = data.total || 0
  } catch (err) {
    showToast('error', err.message)
  } finally {
    taskLoading.value = false
  }
}

function openTaskDialog() {
  taskDialogOpen.value = true
  loadTasks()
}

function closeTaskDialog() {
  taskDialogOpen.value = false
}

function resetSearch() {
  filters.service_name = ''
  filters.route_like = ''
  filters.keyword = ''
  filters.route_method = ''
  filters.route_type = ''
  filters.page = 1
  loadRoutes(1)
}

function formatJSON(value) {
  return JSON.stringify(value || {}, null, 2)
}

function newSchemaNode(options = {}) {
  return {
    id: ++schemaNodeID,
    key: options.key ?? '',
    type: options.type || 'string',
    format: options.format || '',
    title: options.title || '',
    description: options.description || '',
    expanded: options.expanded ?? true,
    children: options.children || []
  }
}

function schemaToNode(schema = {}, key = 'root') {
  const type = schema.type || 'object'
  const node = newSchemaNode({
    key,
    type,
    format: schema.format || '',
    title: schema.title || '',
    description: schema.description || '',
    expanded: true
  })
  if (type === 'object') {
    const properties = schema.properties || {}
    node.children = Object.entries(properties).map(([childKey, childSchema]) => schemaToNode(childSchema, childKey))
  }
  if (type === 'array') {
    node.children = [schemaToNode(schema.items || { type: 'object', properties: {} }, 'items')]
  }
  return node
}

function nodeToSchema(node, isRoot = false) {
  const schema = {
    type: node.type || 'string'
  }
  if (node.format) {
    schema.format = node.format
  }
  if (!isRoot && node.title) {
    schema.title = node.title
  }
  if (!isRoot && node.description) {
    schema.description = node.description
  }
  if (node.type === 'object') {
    const properties = {}
    node.children.forEach((child) => {
      if (child.key && child.key !== 'items') {
        properties[child.key] = nodeToSchema(child)
      }
    })
    schema.properties = properties
  }
  if (node.type === 'array') {
    schema.items = node.children[0] ? nodeToSchema(node.children[0]) : { type: 'object', properties: {} }
  }
  return schema
}

function visibleSchemaRows(root) {
  const rows = []
  function walk(node, depth, parent) {
    rows.push({ node, depth, parent })
    if (!node.expanded) return
    node.children.forEach((child) => walk(child, depth + 1, node))
  }
  if (root) {
    walk(root, 0, null)
  }
  return rows
}

function canHaveChildren(node) {
  return node.type === 'object' || node.type === 'array'
}

function ensureContainerChildren(node) {
  if (node.type === 'array' && node.children.length === 0) {
    node.children.push(newSchemaNode({ key: 'items', type: 'object', children: [] }))
  }
  if (node.type !== 'object' && node.type !== 'array') {
    node.children = []
    node.expanded = false
  }
}

function changeSchemaType(node) {
  if (node.type === 'array') {
    node.key = node.key || 'items'
  }
  if (node.type === 'object') {
    node.expanded = true
  }
  ensureContainerChildren(node)
}

function addSchemaChild(node) {
  if (!canHaveChildren(node)) return
  node.expanded = true
  if (node.type === 'array') {
    if (node.children.length === 0) {
      node.children.push(newSchemaNode({ key: 'items', type: 'object', children: [] }))
    }
    return
  }
  node.children.push(newSchemaNode({ key: `field_${node.children.length + 1}`, type: 'string' }))
}

function removeSchemaNode(parent, node) {
  if (!parent) return
  parent.children = parent.children.filter((child) => child.id !== node.id)
}

function openImportSchema(field) {
  const current = schemaEditors[field]?.[0] ? nodeToSchema(schemaEditors[field][0], true) : { type: 'object', properties: {} }
  jsonImport.visible = true
  jsonImport.field = field
  jsonImport.title = field === 'route_request' ? '导入请求参数 JSON' : '导入返回参数 JSON'
  jsonImport.text = formatJSON(current)
  jsonImport.error = ''
}

function closeImportSchema() {
  jsonImport.visible = false
  jsonImport.field = ''
  jsonImport.title = ''
  jsonImport.text = ''
  jsonImport.error = ''
}

function formatImportJSON() {
  try {
    const schema = JSON.parse(jsonImport.text)
    jsonImport.text = formatJSON(schema)
    jsonImport.error = ''
  } catch (err) {
    jsonImport.error = 'JSON 格式不正确'
  }
}

function confirmImportSchema() {
  try {
    const schema = JSON.parse(jsonImport.text)
    schemaEditors[jsonImport.field] = [schemaToNode(schema)]
    closeImportSchema()
    showToast('success', '导入成功')
  } catch (err) {
    jsonImport.error = 'JSON 格式不正确'
  }
}

function formatTime(value) {
  if (!value) return '-'
  const date = new Date(value)
  if (Number.isNaN(date.getTime())) return '-'
  return date.toLocaleString('zh-CN', { hour12: false })
}

function normalizeImportance(level) {
  const value = Number(level || 0)
  if (value < 0) return 0
  if (value > 5) return 5
  return value
}

function emptyRoute() {
  return {
    service_key: '',
    service_name: filters.service_name || '',
    service_addr: '',
    branch: '',
    commit_id: '',
    route: '',
    route_type: filters.route_type || 'HTTP',
    route_method: filters.route_method || 'GET',
    route_module: '',
    route_request: {},
    route_response: {},
    title: '',
    description: '',
    importance_level: 0,
    source_file: '',
    source_line: 0,
    parser_name: 'manual',
    parser_version: 'manual',
    extra: {}
  }
}

function resetJSONErrors() {
  Object.keys(jsonErrors).forEach((key) => {
    jsonErrors[key] = ''
  })
}

function fillForm(route) {
  Object.keys(form).forEach((key) => {
    delete form[key]
  })
  Object.assign(form, JSON.parse(JSON.stringify(route)))
  schemaEditors.route_request = [schemaToNode(route.route_request || { type: 'object', properties: {} })]
  schemaEditors.route_response = [schemaToNode(route.route_response || { type: 'object', properties: {} })]
  jsonText.extra = formatJSON(route.extra)
  resetJSONErrors()
  message.value = ''
  error.value = ''
}

function startCreate() {
  editingMode.value = 'create'
  editing.value = emptyRoute()
  selectedRoute.value = null
  fillForm(editing.value)
}

function startEdit(route) {
  editingMode.value = 'edit'
  editing.value = route
  selectedRoute.value = route
  fillForm(route)
}

function closeEdit() {
  editing.value = null
  selectedRoute.value = null
}

function showParams(route) {
  editingMode.value = 'params'
  editing.value = null
  selectedRoute.value = route
  message.value = ''
  error.value = ''
}

function parseJSONField(key) {
  try {
    const value = jsonText[key].trim() ? JSON.parse(jsonText[key]) : {}
    jsonErrors[key] = ''
    return value
  } catch (err) {
    jsonErrors[key] = 'JSON 格式不正确'
    return undefined
  }
}

async function saveRoute() {
  const routeRequest = schemaEditors.route_request[0] ? nodeToSchema(schemaEditors.route_request[0], true) : {}
  const routeResponse = schemaEditors.route_response[0] ? nodeToSchema(schemaEditors.route_response[0], true) : {}
  if (!routeRequest || !routeResponse) {
    return
  }

  saving.value = true
  error.value = ''
  message.value = ''
  try {
    const payload = {
      ...form,
      source_line: Number(form.source_line || 0),
      importance_level: normalizeImportance(form.importance_level),
      route_request: routeRequest,
      route_response: routeResponse,
      extra: form.extra || {}
    }
    const isCreate = editingMode.value === 'create'
    const updated = await request(isCreate ? '/api/v1/routes' : `/api/v1/routes/${form.id}`, {
      method: isCreate ? 'POST' : 'PUT',
      body: JSON.stringify(payload)
    })
      if (isCreate) {
        await loadRoutes(1)
        await loadServiceNames()
      } else {
        const index = routes.value.findIndex((item) => item.id === updated.id)
        if (index >= 0) {
          routes.value[index] = updated
      }
    }
    editingMode.value = 'edit'
    editing.value = updated
    fillForm(updated)
    showToast('success', isCreate ? '新增成功' : '保存成功')
  } catch (err) {
    error.value = err.message
    showToast('error', err.message)
  } finally {
    saving.value = false
  }
}

function exportURL(format) {
  const params = new URLSearchParams(buildQuery())
  params.set('format', format)
  params.delete('page')
  params.delete('page_size')
  return `/api/v1/routes/export?${params.toString()}`
}

onMounted(() => {
  loadRoutes(1)
  loadServiceNames()
})
</script>

<template>
  <main class="app-shell">
    <transition name="toast">
      <div v-if="toast.visible" class="toast" :class="toast.type">
        {{ toast.text }}
      </div>
    </transition>

    <header class="topbar">
      <div>
        <h1>Router API</h1>
        <p>服务接口查询与路由信息维护</p>
      </div>
      <div class="top-actions">
        <button class="button scan-task-button" @click="openTaskDialog">扫描任务</button>
        <button class="button primary" @click="startCreate">新增路由</button>
        <a :href="exportURL('csv')" class="button ghost">导出 CSV</a>
        <a :href="exportURL('md')" class="button ghost">导出 MD</a>
      </div>
    </header>

    <teleport to="body">
      <div v-if="taskDialogOpen" class="modal-backdrop" @click.self="closeTaskDialog">
        <section class="modal-panel">
          <div class="modal-head">
            <div>
              <h2>扫描任务</h2>
              <p>共 {{ taskTotal }} 条</p>
            </div>
            <div class="modal-actions">
              <button class="button" :disabled="taskLoading" @click="loadTasks">刷新</button>
              <button class="icon-button" @click="closeTaskDialog">×</button>
            </div>
          </div>
          <div class="table-wrap modal-table-wrap">
            <table class="task-table">
              <thead>
                <tr>
                  <th>ID</th>
                  <th>服务</th>
                  <th>状态</th>
                  <th>触发</th>
                  <th>分支</th>
                  <th>Commit</th>
                  <th>开始时间</th>
                  <th>结束时间</th>
                  <th>错误</th>
                </tr>
              </thead>
              <tbody>
                <tr v-if="taskLoading">
                  <td colspan="9" class="empty">加载中...</td>
                </tr>
                <tr v-else-if="tasks.length === 0">
                  <td colspan="9" class="empty">暂无扫描任务</td>
                </tr>
                <tr v-for="task in tasks" v-else :key="task.id">
                  <td>{{ task.id }}</td>
                  <td>{{ task.project_name }}</td>
                  <td><span class="status-tag" :class="task.status.toLowerCase()">{{ task.status }}</span></td>
                  <td>{{ task.trigger_type }}</td>
                  <td>{{ task.branch || '-' }}</td>
                  <td class="commit-cell">{{ task.commit_id || '-' }}</td>
                  <td>{{ formatTime(task.started_at || task.created_at) }}</td>
                  <td>{{ formatTime(task.finished_at) }}</td>
                  <td class="error-cell">{{ task.error_msg || '-' }}</td>
                </tr>
              </tbody>
            </table>
          </div>
        </section>
      </div>
    </teleport>

    <teleport to="body">
      <div v-if="jsonImport.visible" class="modal-backdrop import-backdrop" @click.self="closeImportSchema">
        <section class="modal-panel json-import-modal">
          <div class="modal-head">
            <div>
              <h2>{{ jsonImport.title }}</h2>
              <p>粘贴或编辑 JSON schema 后导入</p>
            </div>
            <button class="icon-button" @click="closeImportSchema">×</button>
          </div>
          <div class="json-import-body">
            <textarea v-model="jsonImport.text" spellcheck="false" />
            <p v-if="jsonImport.error" class="json-import-error">{{ jsonImport.error }}</p>
          </div>
          <footer class="edit-actions json-import-actions">
            <button class="button" type="button" @click="closeImportSchema">取消</button>
            <button class="button" type="button" @click="formatImportJSON">格式化</button>
            <button class="button primary" type="button" @click="confirmImportSchema">导入</button>
          </footer>
        </section>
      </div>
    </teleport>

    <teleport to="body">
      <div v-if="editing" class="modal-backdrop" @click.self="closeEdit">
        <section class="modal-panel edit-modal">
          <div class="modal-head">
          <h2>{{ editingMode === 'create' ? '新增路由' : '修改路由' }}</h2>
          <button class="icon-button" @click="closeEdit">×</button>
        </div>
          <div class="form-grid edit-modal-body">
          <label><span>服务 Key</span><input v-model.trim="form.service_key" /></label>
          <label><span>服务名</span><input v-model.trim="form.service_name" /></label>
          <label><span>路由</span><input v-model.trim="form.route" /></label>
          <label><span>类型</span><input v-model.trim="form.route_type" /></label>
          <label><span>方法</span><input v-model.trim="form.route_method" /></label>
          <label><span>模块</span><input v-model.trim="form.route_module" /></label>
          <label><span>标题</span><input v-model.trim="form.title" /></label>
          <label>
            <span>重要等级</span>
            <input v-model.number="form.importance_level" type="number" min="0" max="5" />
          </label>
          <label class="wide"><span>描述</span><textarea v-model.trim="form.description" rows="3" /></label>
          <section class="schema-editor wide">
            <div class="schema-editor-head">
              <h3>请求参数</h3>
              <button class="button" type="button" @click="openImportSchema('route_request')">导入 JSON</button>
            </div>
            <div class="schema-rows">
              <div class="schema-row schema-row-head">
                <span>字段</span>
                <span>类型</span>
                <span>格式</span>
                <span>标题</span>
                <span>描述</span>
                <span></span>
              </div>
              <div
                v-for="{ node, depth, parent } in visibleSchemaRows(schemaEditors.route_request[0])"
                :key="node.id"
                class="schema-row"
              >
                <div class="schema-key" :style="{ paddingLeft: `${depth * 18}px` }">
                  <button
                    v-if="canHaveChildren(node)"
                    class="tree-toggle"
                    type="button"
                    @click="node.expanded = !node.expanded"
                  >
                    {{ node.expanded ? '▾' : '▸' }}
                  </button>
                  <span v-else class="tree-spacer"></span>
                  <input v-model.trim="node.key" :disabled="depth === 0 || parent?.type === 'array'" />
                </div>
                <select v-model="node.type" @change="changeSchemaType(node)">
                  <option v-for="type in schemaTypes" :key="type" :value="type">{{ type }}</option>
                </select>
                <input v-model.trim="node.format" placeholder="format" />
                <input v-model.trim="node.title" :disabled="depth === 0" placeholder="标题" />
                <input v-model.trim="node.description" :disabled="depth === 0" placeholder="描述" />
                <div class="schema-actions">
                  <button class="link-button" type="button" :disabled="!canHaveChildren(node)" @click="addSchemaChild(node)">+</button>
                  <button class="link-button danger" type="button" :disabled="depth === 0" @click="removeSchemaNode(parent, node)">×</button>
                </div>
              </div>
            </div>
          </section>

          <section class="schema-editor wide">
            <div class="schema-editor-head">
              <h3>返回参数</h3>
              <button class="button" type="button" @click="openImportSchema('route_response')">导入 JSON</button>
            </div>
            <div class="schema-rows">
              <div class="schema-row schema-row-head">
                <span>字段</span>
                <span>类型</span>
                <span>格式</span>
                <span>标题</span>
                <span>描述</span>
                <span></span>
              </div>
              <div
                v-for="{ node, depth, parent } in visibleSchemaRows(schemaEditors.route_response[0])"
                :key="node.id"
                class="schema-row"
              >
                <div class="schema-key" :style="{ paddingLeft: `${depth * 18}px` }">
                  <button
                    v-if="canHaveChildren(node)"
                    class="tree-toggle"
                    type="button"
                    @click="node.expanded = !node.expanded"
                  >
                    {{ node.expanded ? '▾' : '▸' }}
                  </button>
                  <span v-else class="tree-spacer"></span>
                  <input v-model.trim="node.key" :disabled="depth === 0 || parent?.type === 'array'" />
                </div>
                <select v-model="node.type" @change="changeSchemaType(node)">
                  <option v-for="type in schemaTypes" :key="type" :value="type">{{ type }}</option>
                </select>
                <input v-model.trim="node.format" placeholder="format" />
                <input v-model.trim="node.title" :disabled="depth === 0" placeholder="标题" />
                <input v-model.trim="node.description" :disabled="depth === 0" placeholder="描述" />
                <div class="schema-actions">
                  <button class="link-button" type="button" :disabled="!canHaveChildren(node)" @click="addSchemaChild(node)">+</button>
                  <button class="link-button danger" type="button" :disabled="depth === 0" @click="removeSchemaNode(parent, node)">×</button>
                </div>
              </div>
            </div>
          </section>
        </div>
          <footer class="edit-actions edit-modal-actions">
          <button class="button" @click="closeEdit">取消</button>
          <button class="button primary" :disabled="saving" @click="saveRoute">{{ saving ? '保存中...' : (editingMode === 'create' ? '新增' : '保存') }}</button>
        </footer>
        </section>
      </div>
    </teleport>

    <section class="filters">
      <label>
        <span>服务名</span>
        <select v-model="filters.service_name">
          <option value="">全部服务</option>
          <option v-for="name in serviceNames" :key="name" :value="name">{{ name }}</option>
        </select>
      </label>
      <label>
        <span>路由</span>
        <input v-model.trim="filters.route_like" placeholder="请输入路由" @keyup.enter="loadRoutes(1)" />
      </label>
      <label>
        <span>标题/描述</span>
        <input v-model.trim="filters.keyword" placeholder="请输入标题或描述" @keyup.enter="loadRoutes(1)" />
      </label>
      <label>
        <span>方法</span>
        <select v-model="filters.route_method">
          <option value="">全部</option>
          <option>GET</option>
          <option>POST</option>
          <option>PUT</option>
          <option>PATCH</option>
          <option>DELETE</option>
          <option>TCP</option>
        </select>
      </label>
      <label>
        <span>类型</span>
        <select v-model="filters.route_type">
          <option value="">全部</option>
          <option>HTTP</option>
          <option>TCP</option>
        </select>
      </label>
      <button class="button primary" :disabled="loading" @click="loadRoutes(1)">查询</button>
      <button class="button" :disabled="loading" @click="resetSearch">重置</button>
    </section>

    <section class="content-grid">
      <div class="table-panel">
        <div class="table-meta">
          <strong>路由列表</strong>
          <span>共 {{ total }} 条</span>
        </div>
        <div class="table-wrap">
          <table>
            <thead>
              <tr>
                <th>服务</th>
                <th>类型</th>
                <th>方法</th>
                <th>路由</th>
                <th>标题</th>
                <th>等级</th>
                <th></th>
              </tr>
            </thead>
            <tbody>
              <tr v-if="loading">
                <td colspan="7" class="empty">加载中...</td>
              </tr>
              <tr v-else-if="routes.length === 0">
                <td colspan="7" class="empty">暂无数据</td>
              </tr>
              <tr v-for="route in routes" v-else :key="route.id" :class="{ selected: selectedRoute?.id === route.id }">
                <td>{{ route.service_name }}</td>
                <td><span class="tag">{{ route.route_type }}</span></td>
                <td><span class="tag method">{{ route.route_method }}</span></td>
                <td class="route-path">{{ route.route }}</td>
                <td>{{ route.title || '-' }}</td>
                <td class="stars" :aria-label="`重要等级 ${normalizeImportance(route.importance_level)} 星`">
                  <span v-for="star in 5" :key="star" :class="{ active: star <= normalizeImportance(route.importance_level) }">★</span>
                </td>
                <td class="row-actions">
                  <button class="link-button" @click="showParams(route)">参数</button>
                  <button class="link-button" @click="startEdit(route)">修改</button>
                </td>
              </tr>
            </tbody>
          </table>
        </div>
        <footer class="pager">
          <button class="button" :disabled="!canPrev || loading" @click="loadRoutes(filters.page - 1)">上一页</button>
          <span>第 {{ filters.page }} / {{ totalPages }} 页</span>
          <button class="button" :disabled="!canNext || loading" @click="loadRoutes(filters.page + 1)">下一页</button>
        </footer>
      </div>

      <aside v-if="editingMode === 'params' && selectedRoute" class="edit-panel">
        <div class="edit-head">
          <div>
            <h2>参数详情</h2>
            <p class="panel-subtitle">{{ selectedRoute.route }}</p>
          </div>
          <button class="icon-button" @click="closeEdit">×</button>
        </div>
        <div class="param-detail">
          <section class="param-summary">
            <div>
              <span>标题</span>
              <strong>{{ selectedRoute.title || '-' }}</strong>
            </div>
            <div>
              <span>描述</span>
              <p>{{ selectedRoute.description || '-' }}</p>
            </div>
            <div>
              <span>服务</span>
              <p>{{ selectedRoute.service_name }}</p>
            </div>
            <div>
              <span>方法</span>
              <p>{{ selectedRoute.route_method }}</p>
            </div>
          </section>
          <section>
            <h3>请求参数</h3>
            <pre>{{ formatJSON(selectedRoute.route_request) }}</pre>
          </section>
          <section>
            <h3>返回参数</h3>
            <pre>{{ formatJSON(selectedRoute.route_response) }}</pre>
          </section>
        </div>
      </aside>


    </section>
  </main>
</template>
