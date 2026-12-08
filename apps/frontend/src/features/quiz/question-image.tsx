import { Button, Image, Text, View } from '@tarojs/components';
import { useEffect, useState } from 'react';

import { releaseDownload } from '@/lib/api/client';

import { downloadQuizImage } from './api';

interface ImageState {
    path?: string;
    failed?: boolean;
}

export function QuestionImage({ url, userId }: { url: string; userId: string }) {
    const [image, setImage] = useState<ImageState>({});
    const [attempt, setAttempt] = useState(0);

    useEffect(() => {
        let active = true;
        let localPath: string | undefined;
        async function load() {
            try {
                const path = await downloadQuizImage(url, userId);
                if (active) {
                    localPath = path;
                    setImage({ path });
                } else {
                    releaseDownload(path);
                }
            } catch {
                if (active) {
                    setImage({ failed: true });
                }
            }
        }
        void load();
        return () => {
            active = false;
            if (localPath) {
                releaseDownload(localPath);
            }
        };
    }, [url, userId, attempt]);

    if (image.failed) {
        return (
            <View className="mt-2 flex items-center gap-2">
                <Text className="text-sm text-muted">配图加载失败</Text>
                <Button
                    className="m-0 flex min-h-8 w-fit max-w-full items-center justify-center gap-2 rounded-full border border-solid border-line bg-paper px-3 py-1 text-center text-xs leading-tight font-extrabold text-muted"
                    onClick={() => {
                        setImage({});
                        setAttempt((value) => value + 1);
                    }}
                >
                    重试配图
                </Button>
            </View>
        );
    }
    return image.path ? (
        <Image
            aria-label="题目配图"
            className="mt-3 block h-48 w-full overflow-hidden rounded-2xl border border-solid border-line bg-paper"
            mode="aspectFit"
            src={image.path}
            onError={() => setImage({ failed: true })}
        />
    ) : (
        <Text className="mt-2 block text-sm text-muted">正在加载配图</Text>
    );
}
