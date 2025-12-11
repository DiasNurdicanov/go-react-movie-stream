import { useState, useEffect } from "react";

import Movies from "../movies/Movies";
import axiosConfig from "../../api/axiosConfig";

const Home = ({ updateMovieReview }) => {
  const [movies, setMovies] = useState([])
  const [loading, setLoading] = useState(false)
  const [message, setMessage] = useState()

  useEffect(() => {
    const fetchMovies = async () => {
      setLoading(true);
      setMessage("");

      try {
        const response = await axiosConfig.get("/movies")
        setMovies(response.data)
        if (response.data.length === 0) {
          setMessage("There are currently no movies available")
        }
      } catch (error) {
        console.error("Error fetching movies:", error)
        setMessage("Error fetching movies:")
      } finally {
        setLoading(false)
      }
    }

    fetchMovies()
  }, [])

  return (
    <>
      {loading ? (
        <h2>Loading...</h2>
      ) : (
        <Movies movies={movies} message={message} updateMovieReview={updateMovieReview} />
      )}
    </>
  )
}
export default Home