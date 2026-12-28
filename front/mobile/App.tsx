import AsyncStorage from '@react-native-async-storage/async-storage'
import { useCallback, useEffect, useState } from 'react'
import { Button, ScrollView, StyleSheet, Switch, Text, TextInput, View } from 'react-native'
import { ApiError, setServerAddress } from './src/api/fetcher'
import { getHealth } from './src/api/generated/health/health'
import { createSession, deleteSession } from './src/api/generated/sessions/sessions'
import { getMe } from './src/api/generated/users/users'
import { updateWorkflow, useListWorkflows } from './src/api/generated/workflows/workflows'

const ADDRESS_KEY = 'prototype.serverAddress'

/** One line of the probe log: what was asked and what the server answered. */
const describe = (what: string, outcome: unknown): string => {
  if (outcome instanceof ApiError) {
    return `${what} -> ${String(outcome.status)} ${JSON.stringify(outcome.body)}`
  }
  if (outcome instanceof Error) {
    return `${what} -> network error: ${outcome.message}`
  }
  return `${what} -> 200 ${JSON.stringify(outcome)}`
}

export default function App() {
  const [address, setAddress] = useState('http://localhost:8080')
  const [username, setUsername] = useState('')
  const [password, setPassword] = useState('')
  const [log, setLog] = useState<string[]>([])
  const [ready, setReady] = useState(false)

  const note = useCallback((line: string) => {
    // Also read by the developer with `adb logcat -s ReactNativeJS`.
    console.log(`PROBE ${line}`)
    setLog((previous) => [line, ...previous].slice(0, 12))
  }, [])

  const probe = useCallback(
    async (what: string, call: () => Promise<unknown>) => {
      try {
        note(describe(what, await call()))
      } catch (error) {
        note(describe(what, error))
      }
    },
    [note],
  )

  // Criterion 1: at every launch, ask who the session says we are. A 200 after
  // the app was closed completely means the cookie survived.
  useEffect(() => {
    void (async () => {
      const stored = await AsyncStorage.getItem(ADDRESS_KEY)
      if (stored === null) {
        return
      }
      setAddress(stored)
      setServerAddress(stored)
      setReady(true)
      await probe('LAUNCH GET /api/users/me', getMe)
    })()
  }, [probe])

  const save = async () => {
    setServerAddress(address)
    await AsyncStorage.setItem(ADDRESS_KEY, address)
    setReady(true)
    await probe('GET /api/health', getHealth)
  }

  const workflows = useListWorkflows(undefined, { swr: { enabled: ready } })

  return (
    <ScrollView style={styles.root} contentContainerStyle={styles.screen} keyboardShouldPersistTaps="handled">
      <Text style={styles.title} accessibilityRole="header">
        AREA prototype
      </Text>
      <TextInput
        style={styles.input}
        value={address}
        onChangeText={setAddress}
        autoCapitalize="none"
        autoCorrect={false}
        accessibilityLabel="Server address"
      />
      <Button title="Save address and check" onPress={() => void save()} />
      <TextInput
        style={styles.input}
        value={username}
        onChangeText={setUsername}
        autoCapitalize="none"
        autoCorrect={false}
        accessibilityLabel="Username"
      />
      <TextInput
        style={styles.input}
        value={password}
        onChangeText={setPassword}
        secureTextEntry
        accessibilityLabel="Password"
      />
      <View style={styles.row}>
        <Button
          title="Log in"
          onPress={() =>
            void probe('POST /api/sessions', async () => {
              const session = await createSession({ username, password })
              await workflows.mutate()
              return session
            })
          }
        />
        <Button title="Who am I" onPress={() => void probe('GET /api/users/me', getMe)} />
        <Button
          title="Log out"
          onPress={() =>
            void probe('DELETE /api/sessions/current', async () => {
              await deleteSession()
              await workflows.mutate()
            })
          }
        />
      </View>
      <Text style={styles.heading} accessibilityRole="header">
        Workflows
      </Text>
      {(workflows.data?.items ?? []).map((item) => (
        <View key={item.id} style={styles.item}>
          <Text style={[styles.text, styles.itemName]}>{item.name}</Text>
          <Switch
            value={item.enabled}
            accessibilityLabel={`${item.name}, enabled`}
            onValueChange={(enabled) =>
              void probe(`PATCH /api/workflows/${item.id} enabled=${String(enabled)}`, async () => {
                const answer = await updateWorkflow(item.id, { enabled })
                await workflows.mutate()
                return answer.enabled
              })
            }
          />
        </View>
      ))}
      {(workflows.data?.items.length ?? 0) === 0 && (
        <Text style={styles.text}>
          {workflows.error instanceof ApiError
            ? `error ${String(workflows.error.status)}`
            : 'nothing to show'}
        </Text>
      )}
      <Text style={styles.heading}>Probe log</Text>
      {log.map((line, index) => (
        <Text key={`${String(index)}-${line}`} style={styles.log}>
          {line}
        </Text>
      ))}
    </ScrollView>
  )
}

// Explicit colours everywhere: with the phone in dark mode, the default window is
// black and an unset text colour is black too.
const INK = '#111111'
const styles = StyleSheet.create({
  root: { flex: 1, backgroundColor: '#ffffff' },
  screen: { padding: 16, paddingTop: 48, gap: 8, backgroundColor: '#ffffff' },
  text: { color: INK, fontSize: 16 },
  title: { color: INK, fontSize: 22, fontWeight: '700' },
  heading: { color: INK, fontSize: 18, fontWeight: '600', marginTop: 8 },
  input: {
    borderWidth: 1,
    borderColor: '#555555',
    padding: 8,
    borderRadius: 4,
    color: INK,
    backgroundColor: '#ffffff',
    fontSize: 16,
  },
  row: { flexDirection: 'row', justifyContent: 'space-between' },
  item: { flexDirection: 'row', justifyContent: 'space-between', alignItems: 'center' },
  itemName: { flexShrink: 1 },
  log: { color: INK, fontSize: 12, fontFamily: 'monospace' },
})
