import { useDidHide, useDidShow } from '@tarojs/taro';
import { useEffect, useRef, useState } from 'react';

import { ApiError } from '@/lib/api/response';

interface PollState<T> {
    value?: T;
    error?: string;
}

const interval = 1200;
const timeLimit = 4 * 60 * 1000;

export function usePolling<T extends { status: string }>(load: () => Promise<T>, initialValue?: T) {
    const [state, setState] = useState<PollState<T>>({ value: initialValue });
    const [attempt, setAttempt] = useState(0);
    const [visible, setVisible] = useState(true);
    const terminal = useRef(false);
    const stopPolling = useRef(() => {});

    useDidHide(() => {
        stopPolling.current();
        setVisible(false);
    });
    useDidShow(() => setVisible(true));

    useEffect(() => {
        if (!visible || terminal.current) {
            return;
        }

        let stopped = false;
        let timer: ReturnType<typeof setTimeout> | undefined;
        const deadline = Date.now() + timeLimit;

        function stop() {
            stopped = true;
            clearTimeout(timer);
        }

        async function check() {
            try {
                const value = await load();
                if (stopped) {
                    return;
                }
                if (value.status === 'pending' || value.status === 'running') {
                    if (Date.now() >= deadline) {
                        setState({ value, error: '暂未完成，可以继续查询' });
                        return;
                    }
                    timer = setTimeout(() => void check(), interval);
                } else {
                    terminal.current = true;
                }
                setState({ value });
            } catch (error) {
                if (!stopped) {
                    const inaccessible = error instanceof ApiError && (error.status === 401 || error.status === 404 || error.code === 40100);
                    setState((previous) => ({
                        value: inaccessible ? undefined : previous.value,
                        error: error instanceof Error ? error.message : '查询失败，请重试'
                    }));
                }
            }
        }

        stopPolling.current = stop;
        void check();
        return stop;
    }, [attempt, load, visible]);

    function retry() {
        terminal.current = false;
        setState((previous) => ({ value: previous.value }));
        setAttempt((previous) => previous + 1);
    }

    return { ...state, retry };
}
