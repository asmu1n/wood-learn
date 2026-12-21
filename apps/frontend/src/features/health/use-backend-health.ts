import { useEffect, useState } from 'react';

import { checkBackendHealth } from '@/lib/api/client';
import { ApiError } from '@/lib/api/response';

type HealthState = { status: 'checking' } | { status: 'online' } | { status: 'failed'; message: string; requestId?: string };

export function useBackendHealth() {
    const [state, setState] = useState<HealthState>({ status: 'checking' });
    const [attempt, setAttempt] = useState(0);

    useEffect(() => {
        let active = true;

        checkBackendHealth().then(
            () => {
                if (active) {
                    setState({ status: 'online' });
                }
            },
            (error: unknown) => {
                if (active) {
                    setState(
                        error instanceof ApiError
                            ? { status: 'failed', message: error.message, requestId: error.requestId }
                            : { status: 'failed', message: '健康检查失败' }
                    );
                }
            }
        );

        return () => {
            active = false;
        };
    }, [attempt]);

    function retry() {
        setState({ status: 'checking' });
        setAttempt((previous) => previous + 1);
    }

    return { state, retry };
}
