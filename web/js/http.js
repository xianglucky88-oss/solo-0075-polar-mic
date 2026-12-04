export function client(path) {
    async function request(url, init) {
        const response = await fetch(url, init);
        const body = await response.json();
        if (!response.ok) throw new Error(body.error || `请求失败（${response.status}）`);
        return body;
    }
    return {
        sample: () => request(`${path}/sample`),
        sweepSample: () => request(`${path}/sweep-sample`),
        run: value => request(path, {
            method: 'POST',
            headers: { 'Content-Type': 'application/json' },
            body: JSON.stringify(value),
        }),
    };
}
