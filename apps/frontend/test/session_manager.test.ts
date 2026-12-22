import assert from 'node:assert/strict';
import { test } from 'node:test';

import { createSessionManager, type Session } from '../src/features/auth/session_manager.ts';
import { formatUUID } from '../src/features/quiz/uuid.ts';
import { ApiError } from '../src/lib/api/response.ts';

function session(token: string, userId = 'fixture-user'): Session {
    return { token, userId, expiresAt: new Date(Date.now() + 60_000).toISOString() };
}

const expired = () => new ApiError('http', '未登录', { status: 401, code: 40100 });

test('restores a valid persisted session and renews an expired one', async () => {
    const previous = session('previous');
    let stored: Session | undefined = previous;
    let calls = 0;
    const store = {
        read: () => stored,
        write: (value: Session | undefined) => {
            stored = value;
        },
        login: async () => {
            calls++;
            return session('new');
        }
    };
    assert.deepEqual(await createSessionManager(store).getSession(), previous);
    assert.equal(calls, 0);

    stored = { ...previous, expiresAt: '2000-01-01T00:00:00Z' };
    assert.equal((await createSessionManager(store).getSession()).token, 'new');
    assert.equal(stored?.token, 'new');
    assert.equal(calls, 1);
});

test('merges concurrent HTTP 401 responses into one login and replays original operations', async () => {
    let calls = 0;
    const manager = createSessionManager({
        read: () => session('old'),
        write: () => {},
        login: async () => {
            calls++;
            return session('new');
        }
    });
    const receipts = await Promise.all(
        ['quiz', 'report', 'profile'].map((operation) =>
            manager.withSession(async ({ token }) => {
                if (token === 'old') {
                    throw expired();
                }
                return { operation, token };
            })
        )
    );
    assert.equal(calls, 1);
    assert.deepEqual(
        receipts.map(({ operation }) => operation),
        ['quiz', 'report', 'profile']
    );
    assert.ok(receipts.every(({ token }) => token === 'new'));
});

test('blocks replay if renewed login resolves to a different user', async () => {
    const manager = createSessionManager({
        read: () => session('old'),
        write: () => {},
        login: async () => session('new', 'other-user')
    });
    let attempts = 0;
    await assert.rejects(
        manager.withSession(async () => {
            attempts++;
            throw expired();
        }),
        { code: 40100 }
    );
    assert.equal(attempts, 1);
});

test('a login failure can be retried and a second 401 does not loop', async () => {
    let logins = 0;
    const manager = createSessionManager({
        read: () => undefined,
        write: () => {},
        login: async () => {
            logins++;
            if (logins === 1) {
                throw new Error('offline');
            }
            return session(String(logins));
        }
    });
    await assert.rejects(manager.getSession(), { message: 'offline' });
    await assert.rejects(
        manager.withSession(async () => {
            throw expired();
        }),
        { status: 401 }
    );
    assert.equal(logins, 3);
});

test('converts 16 platform-generated random bytes into a non-zero v4 idempotency key', () => {
    assert.equal(formatUUID(new Uint8Array(16)), '00000000-0000-4000-8000-000000000000');
});
