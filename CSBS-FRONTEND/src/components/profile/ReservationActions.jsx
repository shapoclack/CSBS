import { useState } from 'react';
import { apiService } from '../../services/api';
import { toast } from '../../utils/toast';

const localDateTime = value => {
    const date = new Date(value);
    const pad = n => String(n).padStart(2, '0');
    return `${date.getFullYear()}-${pad(date.getMonth() + 1)}-${pad(date.getDate())}T${pad(date.getHours())}:${pad(date.getMinutes())}`;
};

export default function ReservationActions({ reservation, onChanged }) {
    const [mode, setMode] = useState('');
    const [workspaces, setWorkspaces] = useState([]);
    const [tariffs, setTariffs] = useState([]);
    const [workspace, setWorkspace] = useState(String(reservation.WorkspaceID));
    const [tariff, setTariff] = useState(String(reservation.TariffID));
    const [start, setStart] = useState(localDateTime(reservation.StartTime));
    const [rating, setRating] = useState('5');
    const [comment, setComment] = useState('');
    const [busy, setBusy] = useState(false);
    const canChange = reservation.Status === 'подтверждено' && !reservation.checked_in_at && new Date(reservation.StartTime) > new Date();
    const canReview = reservation.Status === 'подтверждено' && reservation.checked_in_at && new Date(reservation.EndTime) <= new Date() && !reservation.review_rating;
    const selectedWorkspace = workspaces.find(w => String(w.ID) === workspace);
    const matchingTariffs = tariffs.filter(t => t.LocationID === selectedWorkspace?.LocationID);

    const run = async action => {
        setBusy(true);
        try { await action(); await onChanged(); setMode(''); toast.success('Сохранено'); }
        catch (err) { toast.error(err.message); }
        finally { setBusy(false); }
    };
    const openEdit = async () => {
        setBusy(true);
        try { const [w, t] = await Promise.all([apiService.getWorkspaces(), apiService.getTariffs()]); setWorkspaces(w || []); setTariffs(t || []); setMode('edit'); }
        catch (err) { toast.error(err.message); }
        finally { setBusy(false); }
    };
    const change = e => {
        e.preventDefault();
        const selected = matchingTariffs.find(t => String(t.ID) === tariff);
        const beginning = new Date(start);
        if (!selected || Number.isNaN(beginning.getTime())) return toast.error('Выберите место, тариф и время');
        run(() => apiService.manageOwnReservation(reservation.ID, { action: 'change', workspace_id: Number(workspace), tariff_id: Number(tariff), start_time: beginning.toISOString(), end_time: new Date(beginning.getTime() + selected.DurationMinutes * 60000).toISOString() }));
    };
    return <div className="reservation-actions">
        {reservation.review_rating && <div>Ваша оценка: {reservation.review_rating} / 5{reservation.review_comment && <p>{reservation.review_comment}</p>}</div>}
        {!mode && canChange && <div className="row-actions"><button className="btn-ghost" disabled={busy} onClick={openEdit}>Изменить</button><button className="btn-ghost" disabled={busy} onClick={() => { if (window.confirm('Отменить бронирование?')) run(() => apiService.manageOwnReservation(reservation.ID, { action: 'cancel' })); }}>Отменить</button></div>}
        {!mode && canReview && <button className="btn-ghost" onClick={() => setMode('review')}>Оставить отзыв</button>}
        {mode === 'edit' && <form className="reservation-action-form" onSubmit={change}>
            <label>Место<select value={workspace} onChange={e => { setWorkspace(e.target.value); setTariff(''); }} required>{workspaces.filter(w => w.IsActive).map(w => <option key={w.ID} value={w.ID}>{w.NameOrNumber} — {w.Location?.Name || `локация ${w.LocationID}`}</option>)}</select></label>
            <label>Тариф<select value={tariff} onChange={e => setTariff(e.target.value)} required><option value="">Выберите тариф</option>{matchingTariffs.map(t => <option key={t.ID} value={t.ID}>{t.Name} — {t.Price} ₽</option>)}</select></label>
            <label>Начало<input type="datetime-local" required value={start} onChange={e => setStart(e.target.value)} /></label>
            <small>Окончание рассчитывается по длительности тарифа.</small>
            <div className="row-actions"><button className="btn-accent" disabled={busy}>Сохранить</button><button type="button" className="btn-ghost" onClick={() => setMode('')}>Закрыть</button></div>
        </form>}
        {mode === 'review' && <form className="reservation-action-form" onSubmit={e => { e.preventDefault(); run(() => apiService.reviewReservation(reservation.ID, { rating: Number(rating), comment })); }}>
            <label>Оценка<select value={rating} onChange={e => setRating(e.target.value)}>{[5, 4, 3, 2, 1].map(n => <option key={n} value={n}>{n} / 5</option>)}</select></label>
            <label>Комментарий<textarea maxLength={2000} value={comment} onChange={e => setComment(e.target.value)} rows={3} /></label>
            <div className="row-actions"><button className="btn-accent" disabled={busy}>Отправить</button><button type="button" className="btn-ghost" onClick={() => setMode('')}>Закрыть</button></div>
        </form>}
    </div>;
}
