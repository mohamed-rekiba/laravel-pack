import { router, useForm, usePage } from '@inertiajs/react';
import { useEffect, useState } from 'react';

// Throwaway: the Inertia checks of the no-port lab. Each step runs once, and
// sessionStorage holds the step across visits.
type Result = { name: string; pass: boolean; detail: string };

async function report(r: Result) {
    const all: Result[] = JSON.parse(sessionStorage.getItem('lab-results') || '[]');
    all.push(r);
    sessionStorage.setItem('lab-results', JSON.stringify(all));
    await fetch('/lab/report', { method: 'POST', body: JSON.stringify(r) });
}

export default function Lab({ n }: { n: string }) {
    const page = usePage<{ status: string | null }>();
    const { status } = page.props;
    const form = useForm({ name: 'lab' });
    const [results, setResults] = useState<Result[]>([]);

    useEffect(() => {
        const step = sessionStorage.getItem('lab-inertia') || 'start';
        const where = location.pathname + location.search;
        const next = async () => {
            if (step === 'start') {
                await report({ name: 'page-load GET redirect', pass: location.pathname === '/lab/inertia', detail: 'landed on ' + where });
                sessionStorage.setItem('lab-inertia', 'visit');
                setTimeout(() => router.get('/lab/inertia', { n: '2' }), 1000);
            } else if (step === 'visit') {
                await report({ name: 'Inertia link visit', pass: n === '2' && location.search === '?n=2', detail: 'prop n=' + n + ', address ' + where });
                sessionStorage.setItem('lab-inertia', 'post');
                setTimeout(() => form.post('/lab/inertia'), 1000);
            } else if (step === 'post') {
                await report({ name: 'Inertia form post, redirect, flash', pass: status === 'saved' && location.pathname === '/lab/inertia', detail: 'status ' + status + ', address ' + where });
                sessionStorage.setItem('lab-inertia', 'back');
                setTimeout(() => history.back(), 1000);
            } else if (step === 'back') {
                await report({ name: 'Inertia back', pass: n === '2' && location.search === '?n=2', detail: 'prop n=' + n + ', address ' + where });
                sessionStorage.setItem('lab-inertia', 'forward');
                setTimeout(() => history.forward(), 1000);
            } else if (step === 'forward') {
                await report({ name: 'Inertia forward', pass: location.pathname === '/lab/inertia' && location.search === '', detail: 'prop n=' + n + ', address ' + where });
                sessionStorage.setItem('lab-inertia', 'done');
            }
            setResults(JSON.parse(sessionStorage.getItem('lab-results') || '[]'));
        };
        next();
    }, [n, status, page.url]);

    return (
        <div style={{ font: '15px system-ui', margin: 24 }}>
            <h1>No-port lab: all checks</h1>
            <ul>
                {results.map((r, i) => (
                    <li key={i} style={{ color: r.pass ? '#0a7d32' : '#b00020' }}>
                        {(r.pass ? 'PASS ' : 'FAIL ') + r.name + ': ' + r.detail}
                    </li>
                ))}
            </ul>
        </div>
    );
}
