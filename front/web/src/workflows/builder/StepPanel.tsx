import { useEffect, useRef, useState, type Ref } from 'react'
import { useTranslation } from 'react-i18next'
import { useLocation } from 'react-router'
import type { AboutParam, AboutService, ProblemField, WorkflowStep } from '../../api/generated/areaApi.schemas'
import { ErrorMessage } from '../../components/ErrorMessage'
import { FormField } from '../../components/FormField'
import { Button } from '../../components/ui/button'
import {
  DropdownMenu,
  DropdownMenuContent,
  DropdownMenuGroup,
  DropdownMenuItem,
  DropdownMenuLabel,
  DropdownMenuTrigger,
} from '../../components/ui/dropdown-menu'
import { connectionOf, useConnect } from '../../services/connect'
import { useBuilder } from './context'
import { walk } from '../walk'
import { withoutParams } from './draft'
import { useFocusAfterChoice } from './focus'
import { textOf, valueOf } from './params'
import { Refusal } from './Refusal'
import { pickers } from './pickers'
import { forgetDraft, keepDraft } from './savedDraft'
import { reference, sourcesOf, type Source } from './scope'

/** The menu that inserts a reference to a key of an earlier step where the cursor is. */
function InsertValue({ name, sources, insert }: { name: string; sources: Source[]; insert: (text: string) => () => void }) {
  const { t } = useTranslation()
  const { catalog } = useBuilder()
  const focus = useFocusAfterChoice()
  return (
    <DropdownMenu>
      <DropdownMenuTrigger asChild>
        <Button type="button" variant="outline" size="xs" aria-label={t('builder.insertValueOf', { name })}>
          {t('builder.insertValue')} ▾
        </Button>
      </DropdownMenuTrigger>
      <DropdownMenuContent align="start" onCloseAutoFocus={focus.onCloseAutoFocus}>
        {sources.length === 0 ? (
          <DropdownMenuItem aria-disabled="true" onSelect={(event) => event.preventDefault()}>
            {t('builder.noValue')}
          </DropdownMenuItem>
        ) : (
          sources.map(({ step, keys }) => (
            <DropdownMenuGroup key={step.id}>
              <DropdownMenuLabel>
                <span lang="en">{catalog.nodeOf(step.type)?.node.name ?? step.type}</span> ({step.id})
              </DropdownMenuLabel>
              {keys.map((key) => (
                // The focus goes back to the field, where the reference was written.
                <DropdownMenuItem key={key} onSelect={() => focus.then(insert(reference(step.id, key)))}>
                  <code>{key}</code>
                </DropdownMenuItem>
              ))}
            </DropdownMenuGroup>
          ))
        )}
      </DropdownMenuContent>
    </DropdownMenu>
  )
}

/** One parameter of a step, as the server declares it. */
function ParamField({ step, param, sources, refused }: { step: WorkflowStep; param: AboutParam; sources: Source[]; refused: ProblemField[] }) {
  const { t } = useTranslation()
  const { dispatch, catalog, connections } = useBuilder()
  // What the server declares to help fill the parameter, if this client knows it. It reads
  // with the user's connection to the service of the node, so only a working one offers it.
  const service = catalog.nodeOf(step.type)?.service.id
  const offer = param.picker === undefined ? undefined : pickers.get(param.picker)
  const picks = offer !== undefined && service !== undefined && connectionOf(connections, service)?.status === 'connected'
  // The text as typed: "4." stays "4." while the draft already holds 4.
  const [text, setText] = useState(() => textOf(step.params?.[param.name]))
  const input = useRef<HTMLInputElement>(null)
  // The picker leaves when its connection stops working, and the focus with it.
  const hadPicker = useRef(picks)
  useEffect(() => {
    if (hadPicker.current && !picks && document.activeElement === document.body) {
      input.current?.focus()
    }
    hadPicker.current = picks
  }, [picks])

  const change = (next: string) => {
    setText(next)
    dispatch({ type: 'setParam', id: step.id, name: param.name, value: valueOf(param.type, next) })
  }
  const label = `${param.name} (${t(param.required ? 'builder.required' : 'builder.optional')})`
  // The catalogue's words are the server's, in English.
  const hint = param.description === '' ? undefined : <span lang="en">{param.description}</span>
  const error = refused.length > 0 ? <Refusal fields={refused} prefixKey="builder.errors.field" /> : undefined

  const { options } = param
  if (options !== undefined) {
    return (
      <FormField
        label={label}
        hint={hint}
        error={error}
        control={(wiring) => (
          <select
            {...wiring}
            value={text}
            onChange={(event) => change(event.target.value)}
            className="h-9 w-full rounded-md border border-input bg-transparent px-3 text-sm shadow-xs outline-none focus-visible:border-ring focus-visible:ring-[3px] focus-visible:ring-ring/50 aria-invalid:border-destructive"
          >
            <option value="">{t('builder.choose')}</option>
            {/* A value saved before the options changed stays visible, for the server to refuse. */}
            {text !== '' && !options.includes(text) && <option value={text}>{text}</option>}
            {options.map((o) => (
              <option key={o} value={o}>
                {o}
              </option>
            ))}
          </select>
        )}
      />
    )
  }

  /** Writes `value` where the cursor is; returns how to put the cursor after it, once the menu has closed. */
  const insert = (value: string) => {
    const field = input.current
    const start = field?.selectionStart ?? text.length
    const end = field?.selectionEnd ?? start
    change(text.slice(0, start) + value + text.slice(end))
    return () => {
      field?.focus()
      field?.setSelectionRange(start + value.length, start + value.length)
    }
  }

  /** Writes the value chosen over the field; returns how to put the cursor after it, once the menu has closed. */
  const pick = (value: string) => {
    change(value)
    return () => {
      input.current?.focus()
      input.current?.setSelectionRange(value.length, value.length)
    }
  }

  return (
    <FormField
      ref={input as Ref<HTMLInputElement>}
      label={label}
      hint={hint}
      error={error}
      type={param.secret ? 'password' : 'text'}
      value={text}
      onChange={(event) => change(event.target.value)}
    >
      <div className="flex flex-wrap gap-2">
        <InsertValue name={param.name} sources={sources} insert={insert} />
        {picks && offer(pick)}
      </div>
    </FormField>
  )
}

/** Whether the service of the step is connected, and the way to connect it without losing the draft. */
function ConnectionState({ service }: { service: AboutService }) {
  const { t } = useTranslation()
  const { draft, catalog, connections } = useBuilder()
  const { pathname } = useLocation()
  const { starting, failure, connect } = useConnect()
  const connection = connectionOf(connections, service.id)
  if (connections === undefined || connection?.status === 'connected') {
    return undefined
  }
  // A secret never reaches the tab's storage: the user types it again.
  const isSecret = (nodeType: string, name: string) =>
    catalog.nodeOf(nodeType)?.node.params.find((p) => p.name === name)?.secret === true
  const holdsSecret = walk(draft).some(({ step }) => Object.keys(step.params ?? {}).some((name) => isSecret(step.type, name)))

  return (
    <div className="space-y-2 rounded-md border bg-muted p-3 text-sm">
      <p>{t('builder.notConnected', { name: service.name })}</p>
      <Button type="button" size="sm" aria-disabled={starting} onClick={() => {
          if (!starting) {
            // Kept before leaving, forgotten when the browser does not leave:
            // a later return from this service must not come back to it.
            keepDraft(pathname, service.id, withoutParams(draft, isSecret))
            void connect(service.id).then((left) => left || forgetDraft())
          }
        }}
      >
        {t(connection?.status === 'broken' ? 'services.reconnectName' : 'services.connectName', { name: service.name })}
      </Button>
      {/* Not muted: grey on the grey of the box reads at 4.36:1, under AA. */}
      <p className="text-xs">
        {t('builder.keptDraft')} {holdsSecret && t('builder.keptWithoutSecrets')}
      </p>
      <ErrorMessage error={failure} />
    </div>
  )
}

/** The settings of the step chosen on the canvas. */
export function StepPanel({ headingRef }: { headingRef: Ref<HTMLHeadingElement> }) {
  const { t } = useTranslation()
  const { draft, catalog, selected, refusedIn, remove } = useBuilder()
  const { nodeOf } = catalog
  const located = walk(draft).find((l) => l.step.id === selected)

  if (located === undefined) {
    return <p className="p-5 text-sm text-muted-foreground">{t('builder.nothingSelected')}</p>
  }
  const { step } = located
  const found = nodeOf(step.type)
  const params = found?.node.params ?? []
  const refused = refusedIn(step.id)
  const declared = new Set(params.map((p) => p.name))
  const sources = sourcesOf(draft, step.id, (type) => nodeOf(type)?.node.keys ?? [])

  return (
    <div className="space-y-5 p-5">
      <div className="space-y-1">
        <p className="text-xs text-muted-foreground">
          {found?.service.name ?? step.type} · {step.id}
        </p>
        <h2 ref={headingRef} tabIndex={-1} lang="en" className="text-lg font-semibold outline-none">
          {found?.node.name ?? step.type}
        </h2>
        {found === undefined ? (
          <p className="text-sm text-destructive">{t('builder.unknownNode')}</p>
        ) : (
          <p lang="en" className="text-sm text-muted-foreground">
            {found.node.description}
          </p>
        )}
      </div>
      {/* What the server refused in the step itself, or in a parameter it does not declare. */}
      <p role="alert" className="text-sm text-destructive empty:hidden">
        <Refusal fields={refused.filter((f) => f.field === undefined || !declared.has(f.field))} prefixKey="builder.errors.step" />
      </p>
      {/* One per service: why one could not connect is not said of another. */}
      {found?.service.auth === 'oauth2' && <ConnectionState key={found.service.id} service={found.service} />}
      {params.map((param) => (
        <ParamField
          key={`${step.id}:${param.name}`}
          step={step}
          param={param}
          sources={sources}
          refused={refused.filter((f) => f.field === param.name)}
        />
      ))}
      <Button
        type="button"
        variant="outline"
        className="border-destructive text-destructive"
        onClick={() => remove(step.id)}
      >
        {t('builder.removeStep')}
      </Button>
    </div>
  )
}
