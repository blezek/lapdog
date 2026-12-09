import { useQuery } from '@tanstack/react-query'
import { Link } from 'react-router-dom'

import { brakeApi } from './api'
import './Garage61Reminder.css'

export default function Garage61Reminder() {
  const refresh = useQuery({
    queryKey: ['brake-it', 'garage61', 'refresh'],
    queryFn: brakeApi.garageRefresh,
    refetchInterval: 60 * 60 * 1000,
  })
  if (!refresh.data?.reminderDue) return null
  const { dueCount } = refresh.data
  return (
    <div className="garage-reminder" role="status">
      <strong>{dueCount} Garage61 combination{dueCount === 1 ? '' : 's'} due for weekly review.</strong>
      <Link to="/brake-it/garage61">Refresh scenarios or delay the reminder</Link>
    </div>
  )
}
