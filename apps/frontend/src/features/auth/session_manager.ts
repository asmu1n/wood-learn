import { ApiError } from '../../lib/api/response.ts';

export interface Session {
    userId: string;
    token: string;
    expiresAt: string;
}

interface SessionStore {
    read: () => unknown;
    write: (session: Session | undefined) => void;
    login: () => Promise<Session>;
}

function usableSession(value: unknown, now: number): value is Session {
    return (
        typeof value === 'object' &&
        value !== null &&
        'userId' in value &&
        typeof value.userId === 'string' &&
        value.userId.length > 0 &&
        'token' in value &&
        typeof value.token === 'string' &&
        value.token.length > 0 &&
        'expiresAt' in value &&
        typeof value.expiresAt === 'string' &&
        Date.parse(value.expiresAt) > now
    );
}

function unauthorized(error: unknown) {
    return error instanceof ApiError && error.status === 401;
}

export function createSessionManager(store: SessionStore) {
    let session: Session | undefined;
    let restored = false;
    let signingIn: Promise<Session> | undefined;

    function remember(value: Session | undefined) {
        session = value;
        store.write(value);
    }

    function getSession(): Promise<Session> {
        if (!restored) {
            restored = true;
            const saved = store.read();
            if (usableSession(saved, Date.now())) {
                session = saved;
            }
        }

        if (usableSession(session, Date.now())) {
            return Promise.resolve(session);
        }

        signingIn ??= Promise.resolve()
            .then(store.login)
            .then((value) => {
                if (!usableSession(value, Date.now())) {
                    throw new ApiError('protocol', '登录服务返回了无效会话');
                }
                remember(value);
                return value;
            })
            .finally(() => {
                signingIn = undefined;
            });
        return signingIn;
    }

    function forgetIfCurrent(value: Session) {
        if (session?.token === value.token) {
            remember(undefined);
        }
    }

    function verifyUser(value: Session, expectedUserId?: string) {
        if (expectedUserId && value.userId !== expectedUserId) {
            throw new ApiError('business', '登录账号已切换，请返回首页重新开始', { code: 40100 });
        }
    }

    async function withSession<T>(operation: (session: Session) => Promise<T>, expectedUserId?: string): Promise<T> {
        const initial = await getSession();
        verifyUser(initial, expectedUserId);
        try {
            return await operation(initial);
        } catch (error) {
            if (!unauthorized(error)) {
                throw error;
            }
            forgetIfCurrent(initial);
        }

        const renewed = await getSession();
        verifyUser(renewed, initial.userId);
        try {
            return await operation(renewed);
        } catch (error) {
            if (unauthorized(error)) {
                forgetIfCurrent(renewed);
            }
            throw error;
        }
    }

    function currentUserId() {
        return usableSession(session, Date.now()) ? session.userId : undefined;
    }

    return { getSession, withSession, currentUserId };
}
